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

		cov, err := db.GetSearchCoverage(database, req.Topic)
		if err != nil {
			resultChan <- ResponseResult{Error: fmt.Errorf("read search history error: %w", err)}
			return
		}

		// Retrieve whatever is currently cached up to req.Max
		cached, err := db.GetArticlesByTopicAndDate(database, req.Topic, req.Days, req.Max)
		if err != nil {
			resultChan <- ResponseResult{Error: err}
			return
		}

		// Full Cache Hit:
		// Requested days are covered, the requested limit is covered (or we already have enough rows),
		// and at least one query was previously executed.
		if cov.DaysCovered >= req.Days && (cov.LimitCovered >= req.Max || len(cached) >= req.Max) && cov.DaysCovered > 0 {
			for i := range cached {
				cached[i].Source = "CACHE"
			}
			resultChan <- ResponseResult{Articles: cached}
			return
		}

		// Cache Miss or Partial Hit:
		// Either the days window was expanded OR the article limit was increased.
		now := time.Now()
		fromDate := now.AddDate(0, 0, -req.Days).Format("2006-01-02")
		var toDate string

		// If only the date window expanded (and limit did not exceed past coverage),
		// optimize by fetching only the missing older date range.
		if cov.DaysCovered > 0 && req.Days > cov.DaysCovered && req.Max <= cov.LimitCovered {
			toDate = now.AddDate(0, 0, -cov.DaysCovered).Format("2006-01-02")
		}

		// Map URLs already existing in cache before the API call to flag sources accurately
		cachedURLMap := make(map[string]bool)
		for _, item := range cached {
			cachedURLMap[item.URL] = true
		}

		// Query the API
		freshArticles, err := api.FetchNewsWindow(req.APIKey, req.Topic, fromDate, toDate, req.Max)
		if err != nil {
			resultChan <- ResponseResult{Error: fmt.Errorf("api error: %w", err)}
			return
		}

		// Store fresh records in SQLite
		for _, a := range freshArticles {
			parsedTime, parseErr := time.Parse(time.RFC3339, a.PublishedAt)
			if parseErr != nil {
				parsedTime = time.Now()
			}
			_ = db.SaveArticle(database, req.Topic, a.Title, a.Author, parsedTime, a.Description, a.URL)
		}

		// Update tracking for both days and max limit coverage
		_ = db.UpdateSearchCoverage(database, req.Topic, req.Days, req.Max)

		// Read merged results up to req.Max
		allArticles, err := db.GetArticlesByTopicAndDate(database, req.Topic, req.Days, req.Max)
		if err != nil {
			resultChan <- ResponseResult{Error: err}
			return
		}

		for i := range allArticles {
			if cachedURLMap[allArticles[i].URL] {
				allArticles[i].Source = "CACHE"
			} else {
				allArticles[i].Source = "API"
			}
		}

		resultChan <- ResponseResult{Articles: allArticles}
	}()

	jobChan <- job
	res := <-resultChan

	close(jobChan)
	close(resultChan)

	return res.Articles, res.Error
}