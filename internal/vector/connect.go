package vector

import (
	"context"
	"log"

	"github.com/pinecone-io/go-pinecone/v4/pinecone"
)

func ConnectToPinecone(ctx context.Context, apiKey string) (*pinecone.IndexConnection, error) {
	pc, err := pinecone.NewClient(pinecone.NewClientParams{
		ApiKey: apiKey,
	})
	if err != nil {
		log.Fatalf("Failed to create Client: %v", err)
	}

	indexName := "rag-support-index"
	idx, err := pc.DescribeIndex(ctx, indexName)
	if err != nil {
		log.Fatalf("Failed to describe index: %v", err)
	}

	idxConnection, err := pc.Index(pinecone.NewIndexConnParams{Host: idx.Host, Namespace: "support-namespace"})
	if err != nil {
		log.Fatalf("Failed to connect to index: %v", err)
	}

	return idxConnection, nil
}

