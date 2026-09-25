# News Aggregator CLI

Sydney Fronheiser & Jenna Iervolino

This repository contains the source code, Docker configuration, and documentation for Project 1 of Cloud Computing (FALL 2026) at Marist University, instructed by Dr. Rasit O. Topaloglu. 

## Overview
The project is a concurrent Command Line Interface (CLI) application built in Go, and it is packaged as a Docker container. It enables users to search for news articles on any topic, filter results over a specified time window, and set maximum outputs limits. A database is used as a cache layer to optimize response latency and minimize external API calls.

**External API Integration**: Connects to NewsAPI.org to fetch live news articles based on user-defined search queries. 

**Customizeable Search Filters**: 
* Date Window - search within the last N days (entering 2 queries provides news from today and yesterday)
* Article Limit - restricts output to an upper limit of M articles

**Caching Strategy**: 
* Queries results are stored in a lightweight database
* Identical repeat queries are served directly from the local database buffer

**Concurrency**: Built using native Go primitives (goroutines, channels, and synchronization mechanism) to seamlessly process non-blocking, simultaneous requests from multiple users. 

**Docker**: Our goal is to produce the minimal final image size. 

## How to Run 

### Build your Docker image:
With PowerShell:  ``` docker build -t news-cli .```

### Run the interactive CLI again:
With PowerShell:  ```docker run -it --rm --env-file .env news-cli```

### Run Test Script
With PowerShell: ``` docker run --rm --env-file .env -v "${PWD}:/app" -w /app golang:1.24-alpine go test -v ./test/... ```

### Clear Database
With PowerShell: ```rm news.db*```