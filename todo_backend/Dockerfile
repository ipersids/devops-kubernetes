# Build stage
FROM --platform=$BUILDPLATFORM golang:alpine AS builder
ARG TARGETOS TARGETARCH

WORKDIR /app
COPY . .

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o todobackend .

# Runtime stage
FROM alpine:latest

WORKDIR /app
COPY --from=builder /app/todobackend ./todobackend

CMD ["./todobackend"]
