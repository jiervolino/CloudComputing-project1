package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	"news-fetcher/internal/db"
	"news-fetcher/internal/service"
)

func main() {
	// Read API key from environment variable (.env)
	apiKey := os.Getenv("NEWSAPI_KEY")

	// Initialize SQLite connection
	database, err := db.InitDB("news.db")
	if err != nil {
		log.Fatalf("Database initialization error: %v", err)
	}
	defer database.Close()

	reader := bufio.NewReader(os.Stdin)

	fmt.Println("=============================================================")
	fmt.Println("    Welcome to Jenna and Sydney's Interactive News CLI :)    ")
	fmt.Println("=============================================================")

	for {
		fmt.Println("\nEnter search details (or type 'exit' to quit)")

		// 1. Prompt for Topic (repeats until valid input is given)
		var topic string
		for {
			topic = promptInput(reader, "Search Topic")
			if strings.ToLower(topic) == "exit" {
				fmt.Println("Exiting News CLI. Goodbye!")
				return
			}
			if topic != "" {
				break // Valid non-empty topic received
			}
			fmt.Println("Topic cannot be empty. Please enter a valid topic.")
		}

		// 2. Prompt for Days
		daysStr := promptInput(reader, "Days back to query")
		if strings.ToLower(daysStr) == "exit" {
			break
		}
		days, err := strconv.Atoi(daysStr)
		if err != nil || days <= 0 {
			fmt.Println("Invalid number of days. Please enter a positive integer.")
			continue
		}

		// 3. Prompt for Max Articles
		maxStr := promptInput(reader, "Max articles to return")
		if strings.ToLower(maxStr) == "exit" {
			break
		}
		maxArticles, err := strconv.Atoi(maxStr)
		if err != nil || maxArticles <= 0 {
			fmt.Println("Invalid max article count. Please enter a positive integer.")
			continue
		}

		// Package into request job
		job := service.RequestJob{
			Topic:  topic,
			Days:   days,
			Max:    maxArticles,
			APIKey: apiKey,
		}

		fmt.Println("\nProcessing request...")

		// Line 75: Calling ProcessRequestConcurrent cleanly
		articles, err := service.ProcessRequestConcurrent(database, job)
		if err != nil {
			fmt.Printf("Execution error: %v\n", err)
			continue
		}

		fmt.Printf("\nRetrieved %d articles for topic '%s':\n\n", len(articles), topic)
		printArticles(articles)
	}
}

// Helper to display a prompt and read input line
func promptInput(reader *bufio.Reader, label string) string {
	fmt.Printf("%s: ", label)
	input, _ := reader.ReadString('\n')
	return strings.TrimSpace(input)
}

func printArticles(articles []db.CachedArticle) {
	if len(articles) == 0 {
		fmt.Println("No articles found matching your query.")
		return
	}

	for i, a := range articles {
		author := a.Author
		if author == "" {
			author = "Unknown"
		}

		badge := fmt.Sprintf("[%s HIT]", a.Source)

		fmt.Printf("[%d] %s %s\n", i+1, badge, a.Title)
		fmt.Printf("    Author:      %s\n", author)
		fmt.Printf("    Date:        %s\n", a.PublishedAt.Format("2006-01-02 15:04:05"))
		fmt.Printf("    Description: %s\n", a.Description)
		fmt.Printf("    URL:         %s\n\n", a.URL)
	}
}