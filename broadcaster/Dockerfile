# Build stage
FROM golang:alpine AS builder

WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY . .

RUN CGO_ENABLED=0 go build -o broadcaster .

# Runtime stage
FROM alpine:latest

USER nobody

WORKDIR /app
COPY --from=builder /app/broadcaster ./broadcaster

CMD ["./broadcaster"]
