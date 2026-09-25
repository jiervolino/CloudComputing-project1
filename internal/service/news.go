package service

import (
	"database/sql"
	"fmt"
	"time"

	"news-fetcher/internal/api"
	"news-fetcher/internal/db"
)

// RequestJob holds parameters for a search request passed through channels
type RequestJob struct {
	Topic  string
	Days   int
	Max    int
	APIKey string
}

// ResponseResult holds the processed output returned over channels
type ResponseResult struct {
	Articles []db.CachedArticle
	Error    error
	Source   string // "CACHE" or "API"
}

// ProcessRequestConcurrent uses Goroutines and Channels to handle news processing
func ProcessRequestConcurrent(database *sql.DB, job RequestJob) ([]db.CachedArticle, string, error) {
	// Create channels for processing communication
	jobChan := make(chan RequestJob, 1)
	resultChan := make(chan ResponseResult, 1)

	// Launch worker goroutine
	go func() {
		req := <-jobChan

		// Check search history
		coveredDays, err := db.GetSearchCoverage(database, req.Topic)
		if err != nil {
			resultChan <- ResponseResult{Error: fmt.Errorf("read search history error: %w", err)}
			return
		}

		// Full Cache Hit
		if coveredDays >= req.Days {
			cached, err := db.GetArticlesByTopicAndDate(database, req.Topic, req.Days, req.Max)
			resultChan <- ResponseResult{Articles: cached, Error: err, Source: "CACHE"}
			return
		}

		// API Fetch needed
		now := time.Now()
		fromDate := now.AddDate(0, 0, -req.Days).Format("2006-01-02")
		var toDate string
		if coveredDays > 0 {
			toDate = now.AddDate(0, 0, -coveredDays).Format("2006-01-02")
		}

		freshArticles, err := api.FetchNewsWindow(req.APIKey, req.Topic, fromDate, toDate, req.Max)
		if err != nil {
			resultChan <- ResponseResult{Error: fmt.Errorf("api error: %w", err)}
			return
		}

		// Save fresh items to SQLite
		for _, a := range freshArticles {
			parsedTime, _ := time.Parse(time.RFC3339, a.PublishedAt)
			_ = db.SaveArticle(database, req.Topic, a.Title, a.Author, parsedTime, a.Description, a.URL)
		}
		_ = db.UpdateSearchCoverage(database, req.Topic, req.Days)

		// Fetch combined final results
		allArticles, err := db.GetArticlesByTopicAndDate(database, req.Topic, req.Days, req.Max)
		resultChan <- ResponseResult{Articles: allArticles, Error: err, Source: "API"}
	}()

	// Send job into channel
	jobChan <- job

	// Receive result from channel
	res := <-resultChan
	close(jobChan)
	close(resultChan)

	return res.Articles, res.Source, res.Error
}