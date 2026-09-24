# News Aggregator CLI

Sydney Fronheiser & Jenna Iervolino

This repository contains the source code, Docker configuration, and documentation for Project 1 of Cloud Computing (FALL 2026) at Marist University, instructed by Dr. R. O. Topaloglu. 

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
