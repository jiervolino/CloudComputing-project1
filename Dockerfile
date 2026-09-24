# STAGE 1: Build Environment
FROM golang:1.24-alpine AS builder
WORKDIR /app

# Cache dependencies
COPY go.mod go.sum ./
RUN go mod download

# Copy source code and compile a static binary
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o news-cli ./cmd/news-cli

# STAGE 2: Minimal Executable Image
FROM alpine:latest
RUN apk --no-cache add ca-certificates

# Copy binary to system PATH so it doesn't get shadowed by the mount
COPY --from=builder /app/news-cli /usr/local/bin/news-cli

WORKDIR /app
ENTRYPOINT ["news-cli"]