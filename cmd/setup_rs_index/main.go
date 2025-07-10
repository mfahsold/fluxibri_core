package main

import (
	"fmt"
	"os"

	redisearch "github.com/RediSearch/redisearch-go/redisearch"
)

func RunE() error {
	host := os.Getenv("REDIS_RS_HOST")
	if host == "" {
		host = os.Getenv("REDIS_HOST")
		if host == "" {
			host = "localhost"
		}
	}
	port := os.Getenv("REDIS_RS_PORT")
	if port == "" {
		port = os.Getenv("REDIS_PORT")
		if port == "" {
			port = "6379"
		}
	}
	index := os.Getenv("RS_INDEX_NAME")
	if index == "" {
		index = "emb_idx"
	}
	addr := host + ":" + port
	client := redisearch.NewClient(addr, index)
	if _, err := client.Info(); err == nil {
		fmt.Printf("RediSearch index %s exists\n", index)
		return nil
	}
	schema := redisearch.NewSchema(redisearch.DefaultOptions).
		AddField(redisearch.NewTextField("text")).
		AddField(redisearch.NewTextField("title"))
	if err := client.CreateIndex(schema); err != nil {
		return fmt.Errorf("create index: %w", err)
	}
	fmt.Printf("Created RediSearch index %s\n", index)
	return nil
}

func main() {
	if err := RunE(); err != nil {
		fmt.Fprintln(os.Stderr, err)
		os.Exit(1)
	}
}
