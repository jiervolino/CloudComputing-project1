package service

import (
	"database/sql"
	"fmt"
	"sync"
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

type ProcessedArticleResult struct {
	Article db.CachedArticle
	Err     error
}

// ProcessRequestConcurrent coordinates caching, network retrieval, and concurrent ingestion
func ProcessRequestConcurrent(database *sql.DB, job RequestJob) ([]db.CachedArticle, error) {
	cov, err := db.GetSearchCoverage(database, job.Topic)
	if err != nil {
		return nil, fmt.Errorf("read search history error: %w", err)
	}

	// Retrieve whatever is currently cached up to job.Max
	cached, err := db.GetArticlesByTopicAndDate(database, job.Topic, job.Days, job.Max)
	if err != nil {
		return nil, err
	}

	// Full Cache Hit:
	// Requested days are covered, the requested limit is covered (or we already have enough rows),
	// and at least one query was previously executed.
	if cov.DaysCovered >= job.Days && (cov.LimitCovered >= job.Max || len(cached) >= job.Max) && cov.DaysCovered > 0 {
		for i := range cached {
			cached[i].Source = "CACHE"
		}
		return cached, nil
	}

	// Cache Miss or Partial Hit:
	now := time.Now()
	fromDate := now.AddDate(0, 0, -job.Days).Format("2006-01-02")
	var toDate string

	if cov.DaysCovered > 0 && job.Days > cov.DaysCovered && job.Max <= cov.LimitCovered {
		toDate = now.AddDate(0, 0, -cov.DaysCovered).Format("2006-01-02")
	}

	// MUST BE CAPTURED BEFORE INGESTION:
	// Snapshot existing cached URLs so we can distinguish CACHE vs API
	cachedURLMap := make(map[string]bool)
	for _, item := range cached {
		cachedURLMap[item.URL] = true
	}

	// Fetch fresh news articles from API
	freshArticles, err := api.FetchNewsWindow(job.APIKey, job.Topic, fromDate, toDate, job.Max)
	if err != nil {
		return nil, fmt.Errorf("api error: %w", err)
	}

	// Ingest new articles concurrently via worker pool & channels
	if len(freshArticles) > 0 {
		if err := ingestArticlesConcurrently(database, job.Topic, freshArticles); err != nil {
			return nil, err
		}
	}

	// Update tracking for both days and max limit coverage
	_ = db.UpdateSearchCoverage(database, job.Topic, job.Days, job.Max)

	// Read merged results up to job.Max
	allArticles, err := db.GetArticlesByTopicAndDate(database, job.Topic, job.Days, job.Max)
	if err != nil {
		return nil, err
	}

	// Assign Source by slice index to modify the actual struct instances
	for i := range allArticles {
		if cachedURLMap[allArticles[i].URL] {
			allArticles[i].Source = "CACHE"
		} else {
			allArticles[i].Source = "API"
		}
	}

	return allArticles, nil
}

// ingestArticlesConcurrently implements a Worker Pool with Pipeline & Fan-In / Fan-Out
func ingestArticlesConcurrently(database *sql.DB, topic string, raw []api.Article) error {
	numWorkers := 4
	if len(raw) < numWorkers {
		numWorkers = len(raw)
	}

	rawQueue := make(chan api.Article, len(raw))
	resultsChan := make(chan ProcessedArticleResult, len(raw))
	var wg sync.WaitGroup

	// Stage 1 (Fan-Out): Multiple worker goroutines process raw articles
	for w := 0; w < numWorkers; w++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			for item := range rawQueue {
				parsedTime, parseErr := time.Parse(time.RFC3339, item.PublishedAt)
				if parseErr != nil {
					parsedTime = time.Now()
				}

				resultsChan <- ProcessedArticleResult{
					Article: db.CachedArticle{
						Topic:       topic,
						Title:       item.Title,
						Author:      item.Author,
						PublishedAt: parsedTime,
						Description: item.Description,
						URL:         item.URL,
					},
				}
			}
		}()
	}

	// Send jobs into the pipeline
	for _, item := range raw {
		rawQueue <- item
	}
	close(rawQueue)

	// Stage 2: Synchronize and close results channel once all workers finish
	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	// Stage 3 (Fan-In): Collect and persist results from channel safely
	for res := range resultsChan {
		if res.Err != nil {
			continue
		}
		a := res.Article
		_ = db.SaveArticle(database, a.Topic, a.Title, a.Author, a.PublishedAt, a.Description, a.URL)
	}

	return nil
}