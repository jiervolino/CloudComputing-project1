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

	// 1. Retrieve cached items up to job.Max
	cached, err := db.GetArticlesByTopicAndDate(database, job.Topic, job.Days, job.Max)
	if err != nil {
		return nil, err
	}

	// 2. Full Cache Hit Check:
	// If requested days/limits are covered OR we already have enough cached articles to meet job.Max
	if cov.DaysCovered >= job.Days && (cov.LimitCovered >= job.Max || len(cached) >= job.Max) && cov.DaysCovered > 0 {
		if len(cached) > job.Max {
			cached = cached[:job.Max]
		}
		for i := range cached {
			cached[i].Source = "CACHE"
		}
		return cached, nil
	}

	// 3. Partial Cache Hit Check:
	// Calculate how many NEW articles we actually need from the API
	needed := job.Max - len(cached)
	if needed <= 0 {
		for i := range cached {
			cached[i].Source = "CACHE"
		}
		return cached[:job.Max], nil
	}

	// Snapshot existing cached URLs to tag CACHE vs API after merge
	cachedURLMap := make(map[string]bool)
	for _, item := range cached {
		cachedURLMap[item.URL] = true
	}

	// Define search date bounds
	now := time.Now()
	fromDate := now.AddDate(0, 0, -job.Days).Format("2006-01-02")
	var toDate string

	// If expanding days covered, set toDate to avoid re-fetching previously covered days
	if cov.DaysCovered > 0 && job.Days > cov.DaysCovered {
		toDate = now.AddDate(0, 0, -cov.DaysCovered).Format("2006-01-02")
	}

	// 4. Fetch ONLY the missing count ('needed') from the API
	freshArticles, err := api.FetchNewsWindow(job.APIKey, job.Topic, fromDate, toDate, needed)
	if err != nil {
		return nil, fmt.Errorf("api error: %w", err)
	}

	// 5. Ingest fresh articles concurrently via worker pool
	if len(freshArticles) > 0 {
		if err := ingestArticlesConcurrently(database, job.Topic, freshArticles); err != nil {
			return nil, err
		}
	}

	// Update search coverage metadata keeping maximum values
	newDays := job.Days
	if cov.DaysCovered > newDays {
		newDays = cov.DaysCovered
	}
	newMax := job.Max
	if cov.LimitCovered > newMax {
		newMax = cov.LimitCovered
	}
	_ = db.UpdateSearchCoverage(database, job.Topic, newDays, newMax)

	// 6. Retrieve merged results from database up to requested job.Max
	allArticles, err := db.GetArticlesByTopicAndDate(database, job.Topic, job.Days, job.Max)
	if err != nil {
		return nil, err
	}

	// Assign CACHE / API source tags accurately based on initial URL snapshot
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

	// Stage 1 (Fan-Out): Worker goroutines process raw articles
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

	// Send jobs into pipeline
	for _, item := range raw {
		rawQueue <- item
	}
	close(rawQueue)

	// Stage 2: Synchronize workers
	go func() {
		wg.Wait()
		close(resultsChan)
	}()

	// Stage 3 (Fan-In): Persist results to DB safely
	for res := range resultsChan {
		if res.Err != nil {
			continue
		}
		a := res.Article
		_ = db.SaveArticle(database, a.Topic, a.Title, a.Author, a.PublishedAt, a.Description, a.URL)
	}

	return nil
}