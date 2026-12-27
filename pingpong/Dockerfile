# Build stage
FROM --platform=$BUILDPLATFORM golang:alpine AS builder
ARG TARGETOS TARGETARCH
WORKDIR /app

COPY go.mod go.sum ./
RUN go mod download
COPY . .

RUN CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -o pingpong .

# Runtime stage
FROM alpine:3.22

USER nobody

WORKDIR /app
COPY --from=builder /app/pingpong ./pingpong

CMD ["./pingpong"]
