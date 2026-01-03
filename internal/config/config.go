package config

import "os"

type Config struct {
	PineconeAPIKey string
}

func LoadConfig() *Config {
	pineconeAPIKey := os.Getenv("PINECONE_API_KEY")
	if pineconeAPIKey == "" {
		panic("PINECONE_API_KEY environment variable is required")
	}

	return &Config{
		PineconeAPIKey: pineconeAPIKey,
	}
}

