package gateway

import (
	"crypto/subtle"
	"encoding/json"
	"log/slog"
	"net/http"
	"strings"

	"github.com/markovsdima/zyna-push/internal/apns"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type Handler struct {
	apns      *apns.Client
	log       *slog.Logger
	authToken []byte
}

func New(client *apns.Client, log *slog.Logger, authToken string) *Handler {
	return &Handler{apns: client, log: log, authToken: []byte(authToken)}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.Handle("POST /_matrix/push/v1/notify", h.authMiddleware(http.HandlerFunc(h.notify)))
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return mux
}

func (h *Handler) authMiddleware(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		got := []byte(strings.TrimPrefix(r.Header.Get("Authorization"), "Bearer "))
		if subtle.ConstantTimeCompare(got, h.authToken) != 1 {
			http.Error(w, "unauthorized", http.StatusUnauthorized)
			return
		}
		next.ServeHTTP(w, r)
	})
}

// Matrix Push Gateway API request/response.
// https://spec.matrix.org/latest/push-gateway-api/

type notifyRequest struct {
	Notification notification `json:"notification"`
}

type notification struct {
	EventID string   `json:"event_id"`
	RoomID  string   `json:"room_id"`
	Counts  counts   `json:"counts"`
	Devices []device `json:"devices"`
}

type counts struct {
	Unread int `json:"unread"`
}

type device struct {
	AppID   string `json:"app_id"`
	Pushkey string `json:"pushkey"`
}

type notifyResponse struct {
	Rejected []string `json:"rejected"`
}

func (h *Handler) notify(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, maxBodyBytes)
	var req notifyRequest
	if err := json.NewDecoder(r.Body).Decode(&req); err != nil {
		http.Error(w, "invalid json", http.StatusBadRequest)
		return
	}

	rejected := make([]string, 0)
	for _, d := range req.Notification.Devices {
		if d.Pushkey == "" {
			continue
		}
		rej, err := h.apns.Send(apns.Notification{
			DeviceToken: d.Pushkey,
			EventID:     req.Notification.EventID,
			RoomID:      req.Notification.RoomID,
			UnreadCount: req.Notification.Counts.Unread,
		})
		if err != nil {
			h.log.Error("apns send failed",
				"pushkey", truncate(d.Pushkey),
				"event_id", req.Notification.EventID,
				"err", err)
			continue
		}
		if rej {
			h.log.Info("pushkey rejected", "pushkey", truncate(d.Pushkey))
			rejected = append(rejected, d.Pushkey)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(notifyResponse{Rejected: rejected})
}

func truncate(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8] + "…"
}
