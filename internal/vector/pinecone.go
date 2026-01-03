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

type Question struct {
	Question  string `json:"question"`
	GeminiKey string `json:"gemini_key"`
}

type Vector interface {
	UpsertVectors(ctx context.Context, records []*pinecone.IntegratedRecord) error
	AskQuestion(ctx context.Context, question *Question) (string, error)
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
