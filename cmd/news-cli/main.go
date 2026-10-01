package main

import (
	"bufio"
	"fmt"
	"log"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"news-fetcher/internal/db"
	"news-fetcher/internal/service"
)

type MultiQueryResult struct {
	UserIndex int
	Topic     string
	Articles  []db.CachedArticle
	Err       error
	Duration  time.Duration
}

func main() {
	apiKey := os.Getenv("NEWSAPI_KEY")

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
		fmt.Println("\nNew Search Session (or type 'exit' to quit)")

		// Step 0: Prompt how many simultaneous requests to run
		countStr := promptInput(reader, "How many requests would you like to make at once?")
		if strings.ToLower(countStr) == "exit" {
			fmt.Println("Exiting News CLI. Goodbye!")
			return
		}

		reqCount, err := strconv.Atoi(countStr)
		if err != nil || reqCount <= 0 {
			fmt.Println("Invalid count. Please enter a positive integer (e.g. 1, 3, 5).")
			continue
		}

		// Collect jobs for all requested queries
		jobs := make([]service.RequestJob, 0, reqCount)
		for i := 1; i <= reqCount; i++ {
			if reqCount > 1 {
				fmt.Printf("\n--- Details for Request #%d ---\n", i)
			}

			// Prompt for Topic
			var topic string
			for {
				topic = promptInput(reader, fmt.Sprintf("[#%d] Search Topic", i))
				if strings.ToLower(topic) == "exit" {
					fmt.Println("Exiting News CLI. Goodbye!")
					return
				}
				if topic != "" {
					break
				}
				fmt.Println("Topic cannot be empty. Please enter a valid topic.")
			}

			// Prompt for Days
			var days int
			for {
				daysStr := promptInput(reader, fmt.Sprintf("[#%d] Days back to query", i))
				if strings.ToLower(daysStr) == "exit" {
					return
				}
				d, err := strconv.Atoi(daysStr)
				if err == nil && d > 0 {
					days = d
					break
				}
				fmt.Println("Invalid number of days. Please enter a positive integer.")
			}

			// Prompt for Max Articles
			var maxArticles int
			for {
				maxStr := promptInput(reader, fmt.Sprintf("[#%d] Max articles to return", i))
				if strings.ToLower(maxStr) == "exit" {
					return
				}
				m, err := strconv.Atoi(maxStr)
				if err == nil && m > 0 {
					maxArticles = m
					break
				}
				fmt.Println("Invalid max article count. Please enter a positive integer.")
			}

			jobs = append(jobs, service.RequestJob{
				Topic:  topic,
				Days:   days,
				Max:    maxArticles,
				APIKey: apiKey,
			})
		}

		// Single Request Fast Path
		if len(jobs) == 1 {
			fmt.Printf("\nProcessing request for '%s'...\n", jobs[0].Topic)
			articles, err := service.ProcessRequestConcurrent(database, jobs[0])
			if err != nil {
				fmt.Printf("Execution error: %v\n", err)
				continue
			}

			fmt.Printf("\nRetrieved %d articles for topic '%s':\n\n", len(articles), jobs[0].Topic)
			printArticles(articles)
			continue
		}

		// Multiple Requests: Fire all requests concurrently via goroutines and channels
		fmt.Printf("\n[CONCURRENT EXECUTION] Launching %d simultaneous requests across goroutines...\n", len(jobs))
		startAll := time.Now()

		resultsChan := make(chan MultiQueryResult, len(jobs))
		var wg sync.WaitGroup

		for idx, job := range jobs {
			wg.Add(1)
			go func(userNum int, j service.RequestJob) {
				defer wg.Done()
				t0 := time.Now()

				articles, execErr := service.ProcessRequestConcurrent(database, j)
				resultsChan <- MultiQueryResult{
					UserIndex: userNum,
					Topic:     j.Topic,
					Articles:  articles,
					Err:       execErr,
					Duration:  time.Since(t0),
				}
			}(idx+1, job)
		}

		// Close results channel once all goroutines complete
		go func() {
			wg.Wait()
			close(resultsChan)
		}()

		// Channel Receiver (Fan-In): Print each completed query as soon as it arrives
		for res := range resultsChan {
			fmt.Println("=============================================================")
			if res.Err != nil {
				fmt.Printf("Request #%d ('%s') failed in %v: %v\n", res.UserIndex, res.Topic, res.Duration, res.Err)
				continue
			}
			fmt.Printf("Request #%d ('%s') completed in %v - Retrieved %d articles:\n\n", res.UserIndex, res.Topic, res.Duration, len(res.Articles))
			printArticles(res.Articles)
		}

		fmt.Println("=============================================================")
		fmt.Printf("All %d concurrent requests completed in %v\n", len(jobs), time.Since(startAll))
		fmt.Println("=============================================================")
	}
}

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