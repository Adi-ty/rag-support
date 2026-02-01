package vector

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/google/generative-ai-go/genai"
	"github.com/pinecone-io/go-pinecone/v4/pinecone"
	"google.golang.org/api/option"
)

const (
	// Pinecone limit for integrated records with text is 96
	// Using 90 to have some buffer
	maxBatchSize = 90
	// Delay between batches to avoid rate limiting
	batchDelay = 500 * time.Millisecond
	// Max retries for failed batches
	maxRetries = 3
)

func isRateLimitError(err error) bool {
    if err == nil {
        return false
    }
    errStr := err.Error()
    return strings.Contains(errStr, "429") || 
           strings.Contains(errStr, "RESOURCE_EXHAUSTED") ||
           strings.Contains(errStr, "rate limit")
}

type Question struct {
	Question  string `json:"question"`
	GeminiKey string `json:"gemini_key"`
}

type QuickResponseRequest struct {
    CustomerMessage string   `json:"customer_message"`
    TicketSubject   string   `json:"ticket_subject,omitempty"`
    IsInitialContact bool    `json:"is_initial_contact"`
    PreviousMessages []struct {
        Author string `json:"author"`
        Body   string `json:"body"`
    } `json:"previous_messages,omitempty"`
    GeminiKey string `json:"gemini_key"`
}

type QuickResponseResult struct {
    Answer      string   `json:"answer"`
    Sources     []string `json:"sources,omitempty"`
    UsedRAG     bool     `json:"used_rag"`
    Confidence  float32  `json:"confidence,omitempty"`
}

type Vector interface {
	UpsertVectors(ctx context.Context, records []*pinecone.IntegratedRecord) error
	AskQuestion(ctx context.Context, question *Question) (string, error)
	GenerateQuickResponse(ctx context.Context, req *QuickResponseRequest) (*QuickResponseResult, error)
}

type PineconeVector struct {
	indexConn *pinecone.IndexConnection
}

func NewPineconeVector(indexConn *pinecone.IndexConnection) *PineconeVector {
	return &PineconeVector{
		indexConn: indexConn,
	}
}

func (pv *PineconeVector) UpsertVectors(ctx context.Context, records []*pinecone.IntegratedRecord) error {
	totalRecords := len(records)
	totalBatches := (totalRecords + maxBatchSize - 1) / maxBatchSize

	successCount := 0
	for i := 0; i < len(records); i += maxBatchSize {
		end := i + maxBatchSize
		if end > len(records) {
			end = len(records)
		}

		batch := records[i:end]
		batchNum := (i / maxBatchSize) + 1

		// Retry logic for each batch
		var err error
		for attempt := 1; attempt <= maxRetries; attempt++ {
			err = pv.indexConn.UpsertRecords(ctx, batch)
			if err == nil {
				successCount += len(batch)
				fmt.Printf("Batch %d/%d: Upserted %d records (total: %d/%d)\n", batchNum, totalBatches, len(batch), successCount, totalRecords)
				break
			}

			fmt.Printf("Batch %d/%d: Attempt %d failed: %v\n", batchNum, totalBatches, attempt, err)
			if attempt < maxRetries {
				time.Sleep(time.Duration(attempt) * time.Second)
			}
		}

		if err != nil {
			return fmt.Errorf("batch %d failed after %d retries: %w", batchNum, maxRetries, err)
		}

		if end < len(records) {
			time.Sleep(batchDelay)
		}
	}

	return nil
}

func (pv *PineconeVector) AskQuestion(ctx context.Context, question *Question) (string, error) {
	gem, err := genai.NewClient(ctx, option.WithAPIKey(question.GeminiKey))
	if err != nil {
		return "", fmt.Errorf("failed to create Gemini client: %w", err)
	}
	defer gem.Close()

	res, err := pv.indexConn.SearchRecords(ctx, &pinecone.SearchRecordsRequest{
		Query: pinecone.SearchRecordsQuery{
			TopK: 5,
			Inputs: &map[string]interface{}{
				"text": question.Question,
			},
		},
		Fields: &[]string{"chunk_text", "category"},
	})
	if err != nil {
		return "", fmt.Errorf("failed to search Pinecone: %w", err)
	}

	if len(res.Result.Hits) == 0 {
		return "No relevant information found.", nil
	}

	var contextBuilder strings.Builder
	for _, hit := range res.Result.Hits {
		if hit.Fields != nil {
			if chunkText, ok := hit.Fields["chunk_text"]; ok {
				if textValue, ok := chunkText.(string); ok && textValue != "" {
					contextBuilder.WriteString(textValue)
					contextBuilder.WriteString("\n---\n")
				}
			}
		}
	}
	if contextBuilder.Len() == 0 {
		return "No relevant information found.", nil
	}

	model := gem.GenerativeModel("gemini-2.5-flash")
	prompt := fmt.Sprintf(`
		You are a helper agent for Happiness Engineer.

		Use ONLY the context below. If the answer is not there, say:
		"I don't have enough information from the docs."

		Context:
		%s

		Question: %s
	`, contextBuilder.String(), question.Question)

	out, err := model.GenerateContent(ctx, genai.Text(prompt))
	if err != nil {
		return "", fmt.Errorf("failed to generate answer: %w", err)
	}

	return fmt.Sprint(out.Candidates[0].Content.Parts[0]), nil
}

func (pv *PineconeVector) GenerateQuickResponse(ctx context.Context, req *QuickResponseRequest) (*QuickResponseResult, error) {
    gem, err := genai.NewClient(ctx, option.WithAPIKey(req.GeminiKey))
    if err != nil {
        return nil, fmt.Errorf("failed to create Gemini client: %w", err)
    }
    defer gem.Close()

    // Step 1: Extract the technical question/issue from customer message
    extractionModel := gem.GenerativeModel("gemini-2.5-flash")
    extractionPrompt := fmt.Sprintf(`
Analyze this WordPress.com support ticket and extract the main technical question or issue.
Return ONLY the technical question, nothing else.

Customer Message: %s
Ticket Subject: %s

Extract the core technical question that needs documentation lookup.
Format: A clear, searchable question about WordPress.com features or issues.
`, req.CustomerMessage, req.TicketSubject)

    extractionResult, err := extractionModel.GenerateContent(ctx, genai.Text(extractionPrompt))
    if err != nil {
        return nil, fmt.Errorf("failed to extract question: %w", err)
    }

    technicalQuestion := fmt.Sprint(extractionResult.Candidates[0].Content.Parts[0])
    technicalQuestion = strings.TrimSpace(technicalQuestion)

    // Step 2: Search documentation using RAG
    res, err := pv.indexConn.SearchRecords(ctx, &pinecone.SearchRecordsRequest{
        Query: pinecone.SearchRecordsQuery{
            TopK: 5,
            Inputs: &map[string]interface{}{
                "text": technicalQuestion,
            },
        },
        Fields: &[]string{"chunk_text", "category", "source_url"},
    })
    if err != nil {
        return nil, fmt.Errorf("failed to search documentation: %w", err)
    }

    // Step 3: Build context from documentation
    var contextBuilder strings.Builder
    var sources []string
    var avgScore float32
    
    if len(res.Result.Hits) > 0 {
        for _, hit := range res.Result.Hits {
            avgScore += hit.Score
            
            if hit.Fields != nil {
                if chunkText, ok := hit.Fields["chunk_text"]; ok {
                    if textValue, ok := chunkText.(string); ok && textValue != "" {
                        contextBuilder.WriteString(textValue)
                        contextBuilder.WriteString("\n---\n")
                    }
                }
                
                // Collect source URLs
                if sourceURL, ok := hit.Fields["source_url"]; ok {
                    if urlValue, ok := sourceURL.(string); ok && urlValue != "" {
                        sources = append(sources, urlValue)
                    }
                }
            }
        }
        avgScore = avgScore / float32(len(res.Result.Hits))
    }

    // Step 4: Generate customer-facing response using documentation
    responseModel := gem.GenerativeModel("gemini-2.5-flash")
    
    var responsePrompt string
    if contextBuilder.Len() > 0 {
        // We have documentation context
        previousContext := ""
        if len(req.PreviousMessages) > 0 {
            previousContext = "\n\nPrevious Conversation:\n"
            for _, msg := range req.PreviousMessages {
                previousContext += fmt.Sprintf("[%s]: %s\n", msg.Author, msg.Body)
            }
        }

        responsePrompt = fmt.Sprintf(`
You are a friendly WordPress.com support agent chatting with a customer.

STYLE RULES:
- Write like a helpful coworker, NOT a formal document
- Maximum 80 words - be brief
- NO greetings, NO sign-offs, NO "I understand", NO "I apologize"
- Just give the answer directly
- Use "you" and "your" - speak to them personally
- One short paragraph max

Customer asked: %s
%s

Use this info to help:
%s

Write a quick, helpful reply. Get straight to the point.
`, req.CustomerMessage, previousContext, contextBuilder.String())
    } else {
        // No documentation found - general response
        responsePrompt = fmt.Sprintf(`
You are a friendly WordPress.com support agent. The customer asked something we don't have specific docs for.

Customer asked: %s

Write a brief reply (max 50 words):
- Acknowledge you'll look into it
- Ask ONE clarifying question if needed
- NO formal greetings or sign-offs
- Sound like a real person, not a bot
`, req.CustomerMessage)
    }

    responseResult, err := responseModel.GenerateContent(ctx, genai.Text(responsePrompt))
    if err != nil {
		if isRateLimitError(err) {
            return nil, fmt.Errorf("rate limit exceeded")
        }
		if ctx.Err() == context.DeadlineExceeded {
        return nil, fmt.Errorf("request timed out")	
		}
        return nil, fmt.Errorf("failed to generate response: %w", err)
    }

    answer := fmt.Sprint(responseResult.Candidates[0].Content.Parts[0])

    return &QuickResponseResult{
        Answer:     strings.TrimSpace(answer),
        Sources:    sources,
        UsedRAG:    contextBuilder.Len() > 0,
        Confidence: avgScore,
    }, nil
}