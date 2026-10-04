# STAGE 1: Build Environment
FROM golang:1.24-alpine AS builder
# Install certs in the builder stage
RUN apk --no-cache add ca-certificates
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .
RUN CGO_ENABLED=0 GOOS=linux go build -ldflags="-w -s" -o /news-cli ./cmd/news-cli

# STAGE 2: Zero-overhead image (~13 MB)
FROM scratch
# Copy SSL certs so HTTPS queries work
COPY --from=builder /etc/ssl/certs/ca-certificates.crt /etc/ssl/certs/
# Copy the compiled executable
COPY --from=builder /news-cli /news-cli
ENTRYPOINT ["/news-cli"]

