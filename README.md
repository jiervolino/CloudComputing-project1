# News Aggregator CLI

**Authors:** Sydney Fronheiser & Jenna Iervolino  
**Course:** MSCS 621L: Cloud Computing (Fall 2026) — Marist University  
**Instructor:** Dr. Rasit O. Topaloglu  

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

    Welcome to Jenna and Sydney's Interactive News CLI :)    

    Enter search details (or type 'exit' to quit)
    Search Topic: technology
    Days back to query: 3
    Max articles to return: 5


### Run Unit Test Script
Ensure you set the environment varialbe with API key first.

``` docker run --rm -e NEWSAPI_KEY=$env:NEWSAPI_KEY -v "${PWD}:/app" -w /app golang:1.24-alpine go test -v ./test/...```


### Clear Database
```rm news.db*```
## How to Run 

### Build your Docker image:
With PowerShell:  ``` docker build -t news-cli .```

### Run the interactive CLI again:
With PowerShell:  ```docker run -it --rm --env-file .env news-cli```

### Run Test Script
With PowerShell: ``` docker run --rm --env-file .env -v "${PWD}:/app" -w /app golang:1.24-alpine go test -v ./test/... ```

### Clear Database
With PowerShell: ```rm news.db*```
