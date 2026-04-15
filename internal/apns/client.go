package apns

import (
	"encoding/json"
	"fmt"
	"os"

	"github.com/sideshow/apns2"
	"github.com/sideshow/apns2/payload"
	"github.com/sideshow/apns2/token"

	"github.com/markovsdima/zyna-push/internal/config"
)

type Client struct {
	client   *apns2.Client
	bundleID string
}

func New(cfg config.APNsConf) (*Client, error) {
	keyBytes, err := os.ReadFile(cfg.KeyPath)
	if err != nil {
		return nil, fmt.Errorf("read p8 key: %w", err)
	}
	authKey, err := token.AuthKeyFromBytes(keyBytes)
	if err != nil {
		return nil, fmt.Errorf("parse p8 key: %w", err)
	}
	tok := &token.Token{
		AuthKey: authKey,
		KeyID:   cfg.KeyID,
		TeamID:  cfg.TeamID,
	}
	c := apns2.NewTokenClient(tok)
	if cfg.Production {
		c = c.Production()
	} else {
		c = c.Development()
	}
	return &Client{client: c, bundleID: cfg.BundleID}, nil
}

type Notification struct {
	DeviceToken string
	EventID     string
	RoomID      string
	UnreadCount int
}

// Send delivers a silent/mutable push carrying event_id so the iOS NSE can
// fetch and decrypt the event. Returns (rejected, error). rejected=true means
// the device token is permanently invalid and Synapse should drop it.
func (c *Client) Send(n Notification) (rejected bool, err error) {
	p := payload.NewPayload().
		MutableContent().
		AlertLocKey("MESSAGE").
		Sound("default").
		Custom("event_id", n.EventID).
		Custom("room_id", n.RoomID)
	if n.UnreadCount > 0 {
		p = p.Badge(n.UnreadCount)
	}

	notif := &apns2.Notification{
		DeviceToken: n.DeviceToken,
		Topic:       c.bundleID,
		Payload:     p,
		Priority:    apns2.PriorityHigh,
		PushType:    apns2.PushTypeAlert,
	}

	res, err := c.client.Push(notif)
	if err != nil {
		return false, err
	}
	if res.Sent() {
		return false, nil
	}
	if isRejectedReason(res.Reason) {
		return true, nil
	}
	body, _ := json.Marshal(res)
	return false, fmt.Errorf("apns status %d: %s", res.StatusCode, string(body))
}

func isRejectedReason(reason string) bool {
	switch reason {
	case apns2.ReasonBadDeviceToken,
		apns2.ReasonUnregistered,
		apns2.ReasonDeviceTokenNotForTopic:
		return true
	}
	return false
}
