package vector

import (
	"context"
	"fmt"
	"time"

	"github.com/pinecone-io/go-pinecone/v4/pinecone"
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

type Vector interface {
	UpsertVectors(ctx context.Context, records []*pinecone.IntegratedRecord) error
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

