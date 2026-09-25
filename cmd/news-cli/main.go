package main

import (
	"flag"
	"fmt"
	"log"
	"os"

	"news-fetcher/internal/db"
	"news-fetcher/internal/service"
)

func main() {
	topic := flag.String("topic", "technology", "Search topic")
	days := flag.Int("days", 7, "Number of past days to query")
	max := flag.Int("max", 5, "Max number of articles to return")
	apiKeyFlag := flag.String("key", "", "NewsAPI key")
	flag.Parse()

	// Fallback to environment variable if CLI flag is not provided
	apiKey := *apiKeyFlag
	if apiKey == "" {
		apiKey = os.Getenv("NEWSAPI_KEY")
	}

	// Initialize SQLite connection
	database, err := db.InitDB("news.db")
	if err != nil {
		log.Fatalf("Database initialization error: %v", err)
	}
	defer database.Close()

	// Package the command arguments into a request job
	job := service.RequestJob{
		Topic:  *topic,
		Days:   *days,
		Max:    *max,
		APIKey: apiKey,
	}

	// Process search via goroutines and channels
	articles, source, err := service.ProcessRequestConcurrent(database, job)
	if err != nil {
		log.Fatalf("Execution error: %v", err)
	}

	fmt.Printf("[%s HIT] Retrieved %d articles for topic '%s'\n\n", source, len(articles), *topic)
	printArticles(articles)
}

func printArticles(articles []db.CachedArticle) {
	fmt.Printf("Displaying %d articles:\n\n", len(articles))
	for i, a := range articles {
		author := a.Author
		if author == "" {
			author = "Unknown"
		}
		fmt.Printf("[%d] %s\n", i+1, a.Title)
		fmt.Printf("    Author:      %s\n", author)
		fmt.Printf("    Date:        %s\n", a.PublishedAt.Format("2006-01-02 15:04:05"))
		fmt.Printf("    Description: %s\n", a.Description)
		fmt.Printf("    URL:         %s\n\n", a.URL)
	}
}