# Build stage
FROM golang:1.24-alpine AS builder

WORKDIR /app

# Copy go mod files
COPY go.mod go.sum* ./

# Download dependencies
RUN go mod download

# Copy source code
COPY . .

# Build the application for x86_64 (AWS Nitro Enclaves architecture)
RUN CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -a -installsuffix cgo -o tee-verifier-tester .

# Final stage
FROM debian:bookworm-slim

RUN apt-get update && \
    apt-get install -y --no-install-recommends \
    ca-certificates && \
    apt-get clean && \
    rm -rf /var/lib/apt/lists/*

# Copy the binary from builder
COPY --from=builder /app/tee-verifier-tester /root/tee-verifier-tester
COPY entrypoint.sh /root/entrypoint.sh
COPY .env /root/.env

RUN chmod +x /root/entrypoint.sh

# Run the application
CMD ["/root/entrypoint.sh"]
