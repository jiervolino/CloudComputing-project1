package main

import (
	"flag"
	"fmt"
	"log"
	"time"

	"news-fetcher/internal/api"
	"news-fetcher/internal/db"
)

func main() {
	topic := flag.String("topic", "technology", "Search topic")
	days := flag.Int("days", 7, "Number of past days to query")
	max := flag.Int("max", 5, "Max number of articles to return")
	// Check CLI flag first; fallback to environment variable from .env
	apiKey := *apiKeyFlag
	if apiKey == "" {
		apiKey = os.Getenv("NEWSAPI_KEY")
	} 
	flag.Parse()

	database, err := db.InitDB("news.db")
	if err != nil {
		log.Fatalf("Database initialization error: %v", err)
	}
	defer database.Close()

	// 1. Check existing coverage for this topic
	coveredDays, err := db.GetSearchCoverage(database, *topic)
	if err != nil {
		log.Fatalf("Error reading search history: %v", err)
	}

	now := time.Now()

	// Case 1: Full Cache Hit (requested days are already covered in SQLite)
	if coveredDays >= *days {
		fmt.Printf("[CACHE HIT] Full %d days already cached for topic '%s'. Zero API calls needed.\n\n", *days, *topic)
		cached, err := db.GetArticlesByTopicAndDate(database, *topic, *days, *max)
		if err != nil {
			log.Fatalf("Error reading cache: %v", err)
		}
		printArticles(cached)
		return
	}

	// Case 2: Cache Miss or Partial Cache Miss (need to fetch the missing date range)
	if *apiKey == "" {
		log.Fatal("API key required to fetch missing dates.")
	}

	fromDate := now.AddDate(0, 0, -*days).Format("2006-01-02")
	var toDate string

	if coveredDays == 0 {
		fmt.Printf("[CACHE MISS] No cache for topic '%s'. Fetching full range (past %d days) from API...\n\n", *topic, *days)
	} else {
		// Only fetch the gap between coveredDays and requested days!
		toDate = now.AddDate(0, 0, -coveredDays).Format("2006-01-02")
		fmt.Printf("[PARTIAL CACHE HIT] Topic '%s' already cached for %d days. Fetching ONLY gap: %s to %s from API...\n\n",
			*topic, coveredDays, fromDate, toDate)
	}

	freshArticles, err := api.FetchNewsWindow(*apiKey, *topic, fromDate, toDate, *max)
	if err != nil {
		log.Fatalf("API fetch error: %v", err)
	}

	// Save the missing window to the database
	for _, a := range freshArticles {
		parsedTime, _ := time.Parse(time.RFC3339, a.PublishedAt)
		_ = db.SaveArticle(database, *topic, a.Title, a.Author, parsedTime, a.Description, a.URL)
	}

	// Update the coverage in SQLite to the newly expanded range
	_ = db.UpdateSearchCoverage(database, *topic, *days)

	// Pull combined results from the database
	allArticles, err := db.GetArticlesByTopicAndDate(database, *topic, *days, *max)
	if err != nil {
		log.Fatalf("Error retrieving merged articles: %v", err)
	}

	printArticles(allArticles)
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