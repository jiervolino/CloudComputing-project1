package main

import (
	"bufio"	
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"

	// our local packages within project module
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

	// create a new reader for standard input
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

		// Package collected input values into a RequestJob struct expected by the service package		
		job := service.RequestJob{
			Topic:  topic,
			Days:   days,
			Max:    maxArticles,
			APIKey: apiKey,
		}

		fmt.Println("\nProcessing request...")

		// Process search concurrently (fetching, caching, and querying from DB/API)		
		articles, err := service.ProcessRequestConcurrent(database, job)
		if err != nil {
			fmt.Printf("Execution error: %v\n", err)
			continue
		}

		// Print out the total number of retrieved articles and output each article details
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
	// Early exit if slice is empty
	if len(articles) == 0 {
		fmt.Println("No articles found matching your query.")
		return
	}

	// Iterate through each article in the slice
	for i, a := range articles {
		author := a.Author
		// Fallback display if author field is blank
		if author == "" {
			author = "Unknown"
		}

		// Display tag indicating whether data came from local cache or API
		badge := fmt.Sprintf("[%s HIT]", a.Source)

		// Print structured article metadata
		fmt.Printf("[%d] %s %s\n", i+1, badge, a.Title)
		fmt.Printf("    Author:      %s\n", author)
		fmt.Printf("    Date:        %s\n", a.PublishedAt.Format("2006-01-02 15:04:05"))
		fmt.Printf("    Description: %s\n", a.Description)
		fmt.Printf("    URL:         %s\n\n", a.URL)
	}
}