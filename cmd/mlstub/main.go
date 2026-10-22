// Команда mlstub — заглушка ML-сервиса по контракту mlapi. Заменяется настоящим сервисом ML.
package main

import (
	"cmp"
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"alf/internal/mlapi"
	"alf/internal/mlstub"
)

func main() {
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	log := slog.Default()
	agent := mlstub.Agent{}

	mux := http.NewServeMux()
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.Write([]byte("ok")) //nolint:errcheck
	})

	mux.HandleFunc("POST /v1/enrich", func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.EnrichRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		writeJSON(w, mlstub.Enrich(req.News))
	})

	mux.HandleFunc("POST /v1/insight", func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.InsightRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		w.Header().Set("Content-Type", "text/event-stream")
		w.Header().Set("Cache-Control", "no-cache")
		flusher, _ := w.(http.Flusher)
		send := func(event string, data any) {
			raw, _ := json.Marshal(data)
			fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, raw)
			if flusher != nil {
				flusher.Flush()
			}
		}
		ins, err := agent.Run(r.Context(), req, func(s mlapi.Step) {
			send("step", s)
			time.Sleep(150 * time.Millisecond) // чтобы в интерфейсе было видно ход работы
		})
		if err != nil {
			log.Error("insight", "run", req.RunID, "err", err)
			send("error", map[string]string{"message": err.Error()})
			return
		}
		send("insight", ins)
	})

	mux.HandleFunc("POST /v1/chat", func(w http.ResponseWriter, r *http.Request) {
		var req mlapi.ChatRequest
		if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
			http.Error(w, err.Error(), http.StatusBadRequest)
			return
		}
		resp, err := agent.Chat(r.Context(), req)
		if err != nil {
			log.Error("chat", "run", req.RunID, "err", err)
			http.Error(w, err.Error(), http.StatusBadGateway)
			return
		}
		writeJSON(w, resp)
	})

	addr := ":" + cmp.Or(os.Getenv("PORT"), "8090")
	srv := &http.Server{Addr: addr, Handler: mux, ReadHeaderTimeout: 10 * time.Second}
	go func() {
		<-ctx.Done()
		srv.Shutdown(context.Background()) //nolint:errcheck
	}()
	log.Info("ml stub listening", "addr", addr)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("serve", "err", err)
		os.Exit(1)
	}
}

func writeJSON(w http.ResponseWriter, v any) {
	w.Header().Set("Content-Type", "application/json")
	json.NewEncoder(w).Encode(v) //nolint:errcheck
}
