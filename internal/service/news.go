package service

import (
	"database/sql"
	"fmt"
	"time"

	"news-fetcher/internal/api"
	"news-fetcher/internal/db"
)

type RequestJob struct {
	Topic  string
	Days   int
	Max    int
	APIKey string
}

type ResponseResult struct {
	Articles []db.CachedArticle
	Error    error
}

func ProcessRequestConcurrent(database *sql.DB, job RequestJob) ([]db.CachedArticle, error) {
	jobChan := make(chan RequestJob, 1)
	resultChan := make(chan ResponseResult, 1)

	go func() {
		req := <-jobChan

		// Check search history
		coveredDays, err := db.GetSearchCoverage(database, req.Topic)
		if err != nil {
			resultChan <- ResponseResult{Error: fmt.Errorf("read search history error: %w", err)}
			return
		}

		var finalArticles []db.CachedArticle

		// Case 1: Full Cache Hit
		if coveredDays >= req.Days {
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
			toDate = now.AddDate(0, 0, -coveredDays).Format("2006-01-02")
		}

		// Fetch existing articles from DB before making API call
		cachedBefore, _ := db.GetArticlesByTopicAndDate(database, req.Topic, req.Days, req.Max)
		cachedURLMap := make(map[string]bool)
		for _, item := range cachedBefore {
			cachedURLMap[item.URL] = true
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

	jobChan <- job
	res := <-resultChan
	close(jobChan)
	close(resultChan)

	return res.Articles, res.Error
}