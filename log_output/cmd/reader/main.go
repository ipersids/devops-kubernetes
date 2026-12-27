package main

import (
	"context"
	"fmt"
	"html"
	"io"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
)

type LogoutputHandler struct {
	logsPath     string
	getPingsURL  string
	msgENV       string
	infoFilePath string
	client       *http.Client
}

func main() {
	port := os.Getenv("PORT")
	if port == "" {
		log.Fatal("Variable PORT is required")
	}

	logsPath := os.Getenv("LOGS_PATH")
	if logsPath == "" {
		log.Fatal("Variable LOGS_PATH is required")
	}

	getPingsURL := os.Getenv("GET_PINGS")
	if getPingsURL == "" {
		log.Fatal("Variable GET_PINGS is required")
	}

	msgENV := os.Getenv("MESSAGE")
	if msgENV == "" {
		log.Fatal("Variable MESSAGE is required")
	}

	infoFilePath := os.Getenv("INFO_FILE_PATH")
	if infoFilePath == "" {
		log.Fatal("Variable INFO_FILE_PATH is required")
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	app := LogoutputHandler{
		logsPath:     logsPath,
		getPingsURL:  getPingsURL,
		msgENV:       msgENV,
		infoFilePath: infoFilePath,
		client:       &http.Client{Timeout: 5 * time.Second},
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /logoutput", app.handleLogoutput)
	mux.HandleFunc("GET /healthz", app.handleHealthz)

	mux.HandleFunc("GET /{$}", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})

	addr := fmt.Sprintf(":%s", port)

	server := &http.Server{
		Addr:         addr,
		Handler:      mux,
		ReadTimeout:  5 * time.Second,
		WriteTimeout: 10 * time.Second,
		IdleTimeout:  120 * time.Second,
	}

	go func() {
		log.Printf("Server started in port %s", port)
		if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatal("Server failed to start", "error", err)
		}
	}()

	<-ctx.Done()
	log.Print("Shutting down server")

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	if err := server.Shutdown(shutdownCtx); err != nil {
		log.Fatal("Server forced to shutdown", "error", err)
	}
}

// HANDLERS

func (lh *LogoutputHandler) handleLogoutput(w http.ResponseWriter, r *http.Request) {
	logsData, err := os.ReadFile(lh.logsPath)
	if err != nil {
		log.Printf("Failed to read file: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	infoData, err := os.ReadFile(lh.infoFilePath)
	if err != nil {
		log.Printf("Failed to read file: %v", err)
		w.WriteHeader(http.StatusInternalServerError)
		return
	}

	resp, err := lh.getPings(r.Context())
	if err != nil {
		log.Printf("Fetching pings failed: error: %v", err)
		http.Error(w, "Pingpong service is not available", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("Fetching pings got unexpected status code: %d", resp.StatusCode)
		http.Error(w, "Pingpong service is not available", http.StatusInternalServerError)
		return
	}

	pongsData, err := io.ReadAll(resp.Body)
	if err != nil {
		log.Printf("Reading pings response body failed: error: %v", err)
		http.Error(w, "Somthing went wrong", http.StatusInternalServerError)
		return
	}

	message := fmt.Sprintf(`<pre>
	<span style="color:#2e86de">file content:</span> %s
	<span style="color:#10ac84">env variable:</span> MESSAGE=%s
	<span style="color:#10ac84">date:</span> %s
	<span style="color:#af669e">Ping / Pongs:</span> %s
	</pre>`,
		html.EscapeString(string(infoData)),
		html.EscapeString(lh.msgENV),
		html.EscapeString(string(logsData)),
		html.EscapeString(string(pongsData)))
	w.Header().Set("Content-Type", "text/html; charset=utf-8")

	if _, err := w.Write([]byte(message)); err != nil {
		log.Printf("writing response: %v", err)
	}
	fmt.Print(message)
}

func (lh *LogoutputHandler) handleHealthz(w http.ResponseWriter, r *http.Request) {
	resp, err := lh.getPings(r.Context())
	if err != nil {
		log.Printf("Healthz check for pingpong failed: error: %v", err)
		http.Error(w, "Healthz error", http.StatusInternalServerError)
		return
	}
	defer resp.Body.Close()

	if resp.StatusCode != http.StatusOK {
		log.Printf("Healthz check got unexpected status code: %d", resp.StatusCode)
		http.Error(w, "Healthz error", http.StatusInternalServerError)
		return
	}
}

func (lh *LogoutputHandler) getPings(ctx context.Context) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, lh.getPingsURL, nil)
	if err != nil {
		return nil, err
	}
	return lh.client.Do(req)
}
