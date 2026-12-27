package main

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/nats-io/nats.go"
	"github.com/rs/zerolog/log"
)

type store struct {
	nc         *nats.Conn
	client     *http.Client
	webhookURL string
	pod        string
}

type todo struct {
	ID        string `json:"id"`
	Title     string `json:"title"`
	Completed bool   `json:"completed"`
}

type todoEvent struct {
	Action string `json:"action"`
	Todo   todo   `json:"todo"`
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		log.Fatal().Msg("Variable PORT is required")
	}

	natsURL := os.Getenv("NATS_URL")
	if natsURL == "" {
		log.Fatal().Msg("broadcaster: variable NATS_URL is required")
	}

	natsSubject := os.Getenv("NATS_SUBJECT")
	if natsSubject == "" {
		log.Fatal().Msg("pingpong app: variable NATS_SUBJECT is required")
	}

	webhookURL := os.Getenv("DISCORD_WEBHOOK_URL")
	if webhookURL == "" {
		log.Warn().Msg("broadcaster runs without DISCORD_WEBHOOK_URL variable: logging only.")
	}

	pod := os.Getenv("HOSTNAME")

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	nc, err := nats.Connect(natsURL, nats.RetryOnFailedConnect(true), nats.MaxReconnects(-1))
	if err != nil {
		log.Fatal().Err(err).Msg("broadcaster: nats connect")
	}

	app := store{
		nc:         nc,
		client:     &http.Client{Timeout: 10 * time.Second},
		webhookURL: webhookURL,
		pod:        pod,
	}

	if _, err := nc.QueueSubscribe(natsSubject, "broadcaster", app.handleBroadcast); err != nil {
		log.Fatal().Err(err).Msg("broadcaster: nats queue subscription failed")
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", app.handleHealthz)

	addr := fmt.Sprintf(":%s", port)

	server := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Info().Msgf("Server started in port %s", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal().Err(err).Msg("Server failed to start")
		}
	}()

	<-ctx.Done()
	log.Print("Shutting down broadcaster server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	nc.Drain()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Error().Err(err).Msg("Server forced to shutdown")
	}
}

func (s *store) handleHealthz(w http.ResponseWriter, r *http.Request) {
	if !s.nc.IsConnected() {
		http.Error(w, "Broadcaster healthz error", http.StatusServiceUnavailable)
		return
	}
	w.WriteHeader(http.StatusOK)
}

func (s *store) handleBroadcast(msg *nats.Msg) {
	var event todoEvent
	if err := json.Unmarshal(msg.Data, &event); err != nil {
		log.Error().Err(err).Msg("invalid todo event")
		return
	}

	if s.webhookURL == "" {
		log.Info().
			Str("pod", s.pod).
			Str("action", event.Action).
			Str("todo_id", event.Todo.ID).
			Msg(formatMessage(event))
		return
	}

	if err := s.sendToDiscord(formatMessage(event)); err != nil {
		log.Error().Err(err).Str("pod", s.pod).Str("todo_id", event.Todo.ID).Msg("send failed")
		return
	}
	log.Info().Str("pod", s.pod).Str("todo_id", event.Todo.ID).Msg("sent to discord")
}

type allowedMentions struct {
	Parse []string `json:"parse"`
}

type discordMessage struct {
	Username        string          `json:"username"`
	Content         string          `json:"content"`
	AllowedMentions allowedMentions `json:"allowed_mentions"`
}

func (s *store) sendToDiscord(text string) error {
	body, err := json.Marshal(discordMessage{
		Username:        "broadcaster",
		Content:         text,
		AllowedMentions: allowedMentions{Parse: []string{}},
	})
	if err != nil {
		return err
	}

	resp, err := s.client.Post(s.webhookURL, "application/json", bytes.NewReader(body))
	if err != nil {
		return errors.New("discord request failed")
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusNoContent {
		return fmt.Errorf("discord returned status %d", resp.StatusCode)
	}
	return nil
}

func formatMessage(e todoEvent) string {
	switch {
	case e.Action == "created":
		return fmt.Sprintf("📝 **New todo:** %s", e.Todo.Title)
	case e.Todo.Completed:
		return fmt.Sprintf("✅ **Done:** ~~%s~~", e.Todo.Title)
	default:
		return fmt.Sprintf("🔄 **Reopened:** %s", e.Todo.Title)
	}
}
