package vector

import (
	"fmt"
	"net/http"
	"strings"
	"sync"

	"github.com/PuerkitoBio/goquery"
	"github.com/pinecone-io/go-pinecone/v4/pinecone"
)

// fetchResult holds the result of fetching a single URL
type fetchResult struct {
	url  string
	text string
	err  error
}

func fetchPage(url string) (string, error) {
	resp, err := http.Get(url)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()

	doc, err := goquery.NewDocumentFromReader(resp.Body)
	if err != nil {
		return "", err
	}

	var textBuilder strings.Builder

	doc.Find("p, li").Each(func(i int, s *goquery.Selection) {
		t := strings.TrimSpace(s.Text())
		if t != "" {
			textBuilder.WriteString(t)
			textBuilder.WriteString("\n")
		}
	})

	return textBuilder.String(), nil
}

func chunk(text string, size int, overlap int) []string {
	var chunks []string
	runes := []rune(text)

	for start := 0; start < len(runes); start += (size - overlap) {
		end := start + size
		if end > len(runes) {
			end = len(runes)
		}
		chunks = append(chunks, string(runes[start:end]))
	}

	return chunks
}

func BuildSupportRecords(urls []string) ([]*pinecone.IntegratedRecord, error) {
	var records []*pinecone.IntegratedRecord
	id := 1

	// Channel to collect fetch results
	results := make(chan fetchResult, len(urls))
	var wg sync.WaitGroup

	// Launch a goroutine for each URL
	for _, url := range urls {
		wg.Add(1)
		go func(u string) {
			defer wg.Done()
			text, err := fetchPage(u)
			results <- fetchResult{url: u, text: text, err: err}
		}(url)
	}

	// Close the channel when all goroutines are done
	go func() {
		wg.Wait()
		close(results)
	}()

	// Collect and process results
	for res := range results {
		if res.err != nil {
			// Log the error and skip this URL (or return error if you prefer to fail fast)
			fmt.Printf("Warning: Failed to fetch %s: %v\n", res.url, res.err)
			continue
		}

		fmt.Printf("Successfully fetched %s, text length: %d\n", res.url, len(res.text))

		chunks := chunk(res.text, 900, 100)

		for _, c := range chunks {
			rec := &pinecone.IntegratedRecord{
				"_id":        fmt.Sprintf("wp-%05d", id),
				"chunk_text": c,
				"url":        res.url,
				"category":   "wordpress-support",
			}

			records = append(records, rec)
			id++
		}
	}

	fmt.Printf("Total records built: %d\n", len(records))

	return records, nil
}
