package gateway

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"
	"net/http"
	"strconv"
	"strings"

	"github.com/markovsdima/zyna-push/internal/apns"
	"github.com/markovsdima/zyna-push/internal/fcm"
)

const maxBodyBytes = 1 << 20 // 1 MiB

type Handler struct {
	apns      *apns.Client
	apnsAppID string
	fcm       *fcm.Client
	fcmAppID  string
	log       *slog.Logger
}

type Options struct {
	APNsAppID string
	FCMAppID  string
}

func New(apnsClient *apns.Client, fcmClient *fcm.Client, opts Options, log *slog.Logger) *Handler {
	return &Handler{
		apns:      apnsClient,
		apnsAppID: opts.APNsAppID,
		fcm:       fcmClient,
		fcmAppID:  opts.FCMAppID,
		log:       log,
	}
}

func (h *Handler) Routes() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("POST /_matrix/push/v1/notify", h.notify)
	mux.HandleFunc("GET /health", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
		_, _ = w.Write([]byte("ok"))
	})
	return mux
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
	AppID   string                     `json:"app_id"`
	Pushkey string                     `json:"pushkey"`
	Data    map[string]json.RawMessage `json:"data"`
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
		rej, err := h.send(r.Context(), req.Notification, d)
		if err != nil {
			h.log.Error("push send failed",
				"app_id", d.AppID,
				"pushkey", truncate(d.Pushkey),
				"event_id", req.Notification.EventID,
				"err", err)
			continue
		}
		if rej {
			h.log.Info("pushkey rejected", "app_id", d.AppID, "pushkey", truncate(d.Pushkey))
			rejected = append(rejected, d.Pushkey)
		}
	}

	w.Header().Set("Content-Type", "application/json")
	_ = json.NewEncoder(w).Encode(notifyResponse{Rejected: rejected})
}

func (h *Handler) send(ctx context.Context, n notification, d device) (bool, error) {
	switch {
	case h.apnsAppID != "" && d.AppID == h.apnsAppID:
		if h.apns == nil {
			return false, fmt.Errorf("apns provider is not configured")
		}
		return h.apns.Send(apns.Notification{
			DeviceToken: d.Pushkey,
			EventID:     n.EventID,
			RoomID:      n.RoomID,
			UnreadCount: n.Counts.Unread,
		})
	case h.fcmAppID != "" && d.AppID == h.fcmAppID:
		if h.fcm == nil {
			return false, fmt.Errorf("fcm provider is not configured")
		}
		return h.fcm.Send(ctx, fcm.Notification{
			InstallationID: d.Pushkey,
			EventID:        n.EventID,
			RoomID:         n.RoomID,
			UnreadCount:    n.Counts.Unread,
			Data:           fcmData(d.Data),
		})
	default:
		h.log.Warn("unknown app_id", "app_id", d.AppID, "pushkey", truncate(d.Pushkey))
		return false, nil
	}
}

func truncate(s string) string {
	if len(s) <= 8 {
		return s
	}
	return s[:8] + "…"
}

func fcmData(deviceData map[string]json.RawMessage) map[string]string {
	data := make(map[string]string)
	for key, raw := range deviceData {
		if key == "default_payload" || key == "url" || key == "format" {
			continue
		}
		if isReservedFCMDataKey(key) {
			continue
		}
		if value, ok := rawString(raw); ok {
			data[key] = value
		}
	}

	if raw, ok := deviceData["default_payload"]; ok {
		for key, value := range defaultPayload(raw) {
			data[key] = value
		}
	}
	return data
}

func defaultPayload(raw json.RawMessage) map[string]string {
	var payload map[string]json.RawMessage
	if err := json.Unmarshal(raw, &payload); err == nil {
		return stringMap(payload)
	}

	var encoded string
	if err := json.Unmarshal(raw, &encoded); err == nil {
		if err := json.Unmarshal([]byte(encoded), &payload); err == nil {
			return stringMap(payload)
		}
	}
	return nil
}

func stringMap(raw map[string]json.RawMessage) map[string]string {
	data := make(map[string]string, len(raw))
	for key, value := range raw {
		if isReservedFCMDataKey(key) {
			continue
		}
		if s, ok := rawString(value); ok {
			data[key] = s
		}
	}
	return data
}

func rawString(raw json.RawMessage) (string, bool) {
	var s string
	if err := json.Unmarshal(raw, &s); err == nil {
		return s, true
	}
	var n json.Number
	if err := json.Unmarshal(raw, &n); err == nil {
		return n.String(), true
	}
	var b bool
	if err := json.Unmarshal(raw, &b); err == nil {
		return strconv.FormatBool(b), true
	}
	return "", false
}

func isReservedFCMDataKey(key string) bool {
	lower := strings.ToLower(key)
	return lower == "from" ||
		lower == "message_type" ||
		lower == "gcm" ||
		strings.HasPrefix(lower, "gcm.") ||
		strings.HasPrefix(lower, "google")
}
