package service

import (
	"database/sql"
	"fmt"
	"time"

	// local packages for internal API and database
	"news-fetcher/internal/api"
	"news-fetcher/internal/db"
)

// RequestJob encapsulates the user input needed to query news.
type RequestJob struct {
	Topic  string
	Days   int
	Max    int
	APIKey string
}

// ResponseResult is a wrapper struct passed through channels containing either data or an error.
type ResponseResult struct {
	Articles []db.CachedArticle
	Error    error
}

// ProcessRequestConcurrent handles news retrieval using goroutines, channels, and a caching system.
func ProcessRequestConcurrent(database *sql.DB, job RequestJob) ([]db.CachedArticle, error) {
	// Create buffered channels with size 1 for asynchronous job communication
	jobChan := make(chan RequestJob, 1)
	resultChan := make(chan ResponseResult, 1)

	// Launch a background goroutine to handle processing concurrently
	go func() {
		// Receive the job from jobChan (blocking wait until job is sent)
		req := <-jobChan

		// Check database to see how many days back have already been searched for this topic		
		coveredDays, err := db.GetSearchCoverage(database, req.Topic)
		if err != nil {
			resultChan <- ResponseResult{Error: fmt.Errorf("read search history error: %w", err)}
			return
		}

		var finalArticles []db.CachedArticle

		// Case 1: Full Cache Hit
		if coveredDays >= req.Days {
			// If requested days are within already-covered history, bypass API call completely
			cached, err := db.GetArticlesByTopicAndDate(database, req.Topic, req.Days, req.Max)
			if err != nil {
				resultChan <- ResponseResult{Error: err}
				return
			}
			// Mark all retrieved articles as CACHE
			for i := range cached {
				cached[i].Source = "CACHE"
			}
			resultChan <- ResponseResult{Articles: cached}
			return
		}

		// Case 2: API Fetch needed for missing dates
		now := time.Now()
		fromDate := now.AddDate(0, 0, -req.Days).Format("2006-01-02")
		var toDate string
		if coveredDays > 0 {
			// If partially covered, only ask API for dates older than what we already have
			toDate = now.AddDate(0, 0, -coveredDays).Format("2006-01-02")
		}

		// Fetch existing articles from DB before making API call
		cachedBefore, _ := db.GetArticlesByTopicAndDate(database, req.Topic, req.Days, req.Max)
		cachedURLMap := make(map[string]bool)
		for _, item := range cachedBefore {
			cachedURLMap[item.URL] = true
		}

		// Fetch missing articles from external API
		freshArticles, err := api.FetchNewsWindow(req.APIKey, req.Topic, fromDate, toDate, req.Max)
		if err != nil {
			resultChan <- ResponseResult{Error: fmt.Errorf("api error: %w", err)}
			return
		}

		// Insert newly fetched articles into SQLite database		
		for _, a := range freshArticles {
			parsedTime, _ := time.Parse(time.RFC3339, a.PublishedAt)
			_ = db.SaveArticle(database, req.Topic, a.Title, a.Author, parsedTime, a.Description, a.URL)
		}
		// Expand search coverage in database to match requested days
		_ = db.UpdateSearchCoverage(database, req.Topic, req.Days)

		// Get all combined articles from DB
		allArticles, err := db.GetArticlesByTopicAndDate(database, req.Topic, req.Days, req.Max)
		if err != nil {
			resultChan <- ResponseResult{Error: err}
			return
		}

		// Tag each article depending on whether it existed in DB before this query
		for i := range allArticles {
			if cachedURLMap[allArticles[i].URL] {
				allArticles[i].Source = "CACHE"
			} else {
				allArticles[i].Source = "API"
			}
			finalArticles = append(finalArticles, allArticles[i])
		}

		resultChan <- ResponseResult{Articles: finalArticles}
	}()

	// Send input job to the channel
	jobChan <- job
	
	// Wait for and receive response from goroutine
	res := <-resultChan
	
	// Clean up channels
	close(jobChan)
	close(resultChan)

	return res.Articles, res.Error
}