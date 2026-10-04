package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"net/url"
)

type Article struct {
	Title       string `json:"title"`
	Author      string `json:"author"`
	PublishedAt string `json:"publishedAt"`
	Description string `json:"description"`
	URL         string `json:"url"`
}

type NewsAPIResponse struct {
	Status       string    `json:"status"`
	TotalResults int       `json:"totalResults"`
	Articles     []Article `json:"articles"`
	Message      string    `json:"message,omitempty"`
}

// FetchNewsWindow queries newsapi.org within an exact date range [fromDate, toDate]
func FetchNewsWindow(apiKey, topic, fromDate, toDate string, maxArticles int) ([]Article, error) {
	endpoint := "https://newsapi.org/v2/everything"
	params := url.Values{}
	params.Add("q", topic)
	
	if fromDate != "" {
		params.Add("from", fromDate)
	}
	if toDate != "" {
		params.Add("to", toDate)
	}
	
	params.Add("pageSize", fmt.Sprintf("%d", maxArticles))
	params.Add("sortBy", "publishedAt")
	params.Add("apiKey", apiKey)

	resp, err := http.Get(fmt.Sprintf("%s?%s", endpoint, params.Encode()))
	if err != nil {
		return nil, fmt.Errorf("failed to make HTTP request: %w", err)
	}
	defer resp.Body.Close()

	var apiResp NewsAPIResponse
	if err := json.NewDecoder(resp.Body).Decode(&apiResp); err != nil {
		return nil, fmt.Errorf("failed to decode JSON response: %w", err)
	}

	if apiResp.Status != "ok" {
		return nil, fmt.Errorf("newsapi error: %s", apiResp.Message)
	}

	return apiResp.Articles, nil
}