package db

import (
	"database/sql"
	"fmt"
	"time"

	_ "modernc.org/sqlite"
)

type CachedArticle struct {
	ID          int64
	Topic       string
	Title       string
	Author      string
	PublishedAt time.Time
	Description string
	URL         string
	Source      string // "CACHE" or "API"
}

// InitDB initializes tables for articles and search history tracking
func InitDB(dbPath string) (*sql.DB, error) {
	// Enable WAL mode & busy timeout directly in the connection string
	dsn := fmt.Sprintf("%s?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)", dbPath)
	db, err := sql.Open("sqlite", dsn)
	if err != nil {
		return nil, fmt.Errorf("failed to open sqlite database: %w", err)
	}

	// Restrict open write connections to avoid database lock collisions under high concurrency
	db.SetMaxOpenConns(1)

	createTableQuery := `
	CREATE TABLE IF NOT EXISTS articles (
		id INTEGER PRIMARY KEY AUTOINCREMENT,
		topic TEXT NOT NULL,
		title TEXT NOT NULL,
		author TEXT,
		published_at DATETIME NOT NULL,
		description TEXT,
		url TEXT NOT NULL UNIQUE
	);
	CREATE INDEX IF NOT EXISTS idx_topic_date ON articles(topic, published_at);

	CREATE TABLE IF NOT EXISTS searches (
		topic TEXT PRIMARY KEY,
		max_days_covered INTEGER NOT NULL,
		last_queried_at DATETIME NOT NULL
	);
	`
	if _, err := db.Exec(createTableQuery); err != nil {
		db.Close()
		return nil, fmt.Errorf("failed to initialize schema: %w", err)
	}

	return db, nil
}

// GetSearchCoverage checks how many past days are already covered in the database for a topic
func GetSearchCoverage(db *sql.DB, topic string) (int, error) {
	query := `SELECT max_days_covered FROM searches WHERE topic = ?;`
	var daysCovered int
	err := db.QueryRow(query, topic).Scan(&daysCovered)
	if err == sql.ErrNoRows {
		return 0, nil // Never searched before
	}
	if err != nil {
		return 0, fmt.Errorf("failed to get search coverage: %w", err)
	}
	return daysCovered, nil
}

// UpdateSearchCoverage records the expanded coverage for a topic
func UpdateSearchCoverage(db *sql.DB, topic string, days int) error {
	query := `
	INSERT INTO searches (topic, max_days_covered, last_queried_at)
	VALUES (?, ?, ?)
	ON CONFLICT(topic) DO UPDATE SET
		max_days_covered = MAX(max_days_covered, excluded.max_days_covered),
		last_queried_at = excluded.last_queried_at;
	`
	_, err := db.Exec(query, topic, days, time.Now())
	return err
}

// GetArticlesByTopicAndDate retrieves cached articles for a topic within N days
func GetArticlesByTopicAndDate(db *sql.DB, topic string, days int, maxLimit int) ([]CachedArticle, error) {
	fromDate := time.Now().AddDate(0, 0, -days)

	query := `
	SELECT id, topic, title, COALESCE(author, 'Unknown'), published_at, COALESCE(description, ''), url
	FROM articles
	WHERE topic = ? AND published_at >= ?
	ORDER BY published_at DESC
	LIMIT ?;
	`

	rows, err := db.Query(query, topic, fromDate, maxLimit)
	if err != nil {
		return nil, fmt.Errorf("database query failed: %w", err)
	}
	defer rows.Close()

	var results []CachedArticle
	for rows.Next() {
		var a CachedArticle
		if err := rows.Scan(&a.ID, &a.Topic, &a.Title, &a.Author, &a.PublishedAt, &a.Description, &a.URL); err != nil {
			return nil, fmt.Errorf("row scan failed: %w", err)
		}
		results = append(results, a)
	}

	return results, nil
}

// SaveArticle inserts an article into SQLite; ignores if URL already exists
func SaveArticle(db *sql.DB, topic, title, author string, publishedAt time.Time, description, articleURL string) error {
	query := `
	INSERT OR IGNORE INTO articles (topic, title, author, published_at, description, url)
	VALUES (?, ?, ?, ?, ?, ?);
	`
	_, err := db.Exec(query, topic, title, author, publishedAt, description, articleURL)
	return err
}