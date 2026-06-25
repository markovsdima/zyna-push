package fcm

import (
	"bytes"
	"context"
	"crypto"
	"crypto/rand"
	"crypto/rsa"
	"crypto/sha256"
	"crypto/x509"
	"encoding/base64"
	"encoding/json"
	"encoding/pem"
	"fmt"
	"io"
	"net/http"
	"net/url"
	"os"
	"strconv"
	"sync"
	"time"

	"github.com/markovsdima/zyna-push/internal/config"
)

const firebaseMessagingScope = "https://www.googleapis.com/auth/firebase.messaging"
const defaultTokenURI = "https://oauth2.googleapis.com/token"
const maxDataPayloadBytes = 4096

type Client struct {
	client      *http.Client
	projectID   string
	serviceAcct serviceAccount
	privateKey  *rsa.PrivateKey

	mu    sync.Mutex
	token accessToken
}

type serviceAccount struct {
	ProjectID    string `json:"project_id"`
	PrivateKeyID string `json:"private_key_id"`
	PrivateKey   string `json:"private_key"`
	ClientEmail  string `json:"client_email"`
	TokenURI     string `json:"token_uri"`
}

type accessToken struct {
	Value  string
	Expiry time.Time
}

func New(cfg config.FCMConf) (*Client, error) {
	data, err := os.ReadFile(cfg.ServiceAccountPath)
	if err != nil {
		return nil, fmt.Errorf("read service account: %w", err)
	}

	var sa serviceAccount
	if err := json.Unmarshal(data, &sa); err != nil {
		return nil, fmt.Errorf("parse service account: %w", err)
	}
	if sa.ClientEmail == "" || sa.PrivateKey == "" {
		return nil, fmt.Errorf("service account: client_email and private_key are required")
	}
	if sa.TokenURI == "" {
		sa.TokenURI = defaultTokenURI
	}

	privateKey, err := parsePrivateKey(sa.PrivateKey)
	if err != nil {
		return nil, err
	}

	return &Client{
		client:      &http.Client{Timeout: 15 * time.Second},
		projectID:   cfg.ProjectID,
		serviceAcct: sa,
		privateKey:  privateKey,
	}, nil
}

type Notification struct {
	InstallationID string
	EventID        string
	RoomID         string
	UnreadCount    int
	Data           map[string]string
}

func (c *Client) Send(ctx context.Context, n Notification) (rejected bool, err error) {
	token, err := c.accessToken(ctx)
	if err != nil {
		return false, err
	}

	data := make(map[string]string, len(n.Data)+3)
	for k, v := range n.Data {
		if k != "" {
			data[k] = v
		}
	}
	if n.EventID != "" {
		data["event_id"] = n.EventID
	}
	if n.RoomID != "" {
		data["room_id"] = n.RoomID
	}
	data["unread"] = strconv.Itoa(n.UnreadCount)
	if size := dataPayloadSize(data); size > maxDataPayloadBytes {
		return false, fmt.Errorf("fcm data payload too large: %d bytes", size)
	}

	body := sendRequest{
		Message: message{
			FID:     n.InstallationID,
			Data:    data,
			Android: &androidConfig{Priority: "HIGH"},
		},
	}
	payload, err := json.Marshal(body)
	if err != nil {
		return false, err
	}

	endpoint := fmt.Sprintf("https://fcm.googleapis.com/v1/projects/%s/messages:send", url.PathEscape(c.projectID))
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, endpoint, bytes.NewReader(payload))
	if err != nil {
		return false, err
	}
	req.Header.Set("Authorization", "Bearer "+token)
	req.Header.Set("Content-Type", "application/json")

	res, err := c.client.Do(req)
	if err != nil {
		return false, err
	}
	defer res.Body.Close()

	resBody, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return false, err
	}
	if res.StatusCode >= 200 && res.StatusCode < 300 {
		return false, nil
	}

	apiErr := parseAPIError(resBody)
	if isRejectedError(apiErr) {
		return true, nil
	}
	return false, fmt.Errorf("fcm status %d: %s", res.StatusCode, apiErr.String())
}

type sendRequest struct {
	Message message `json:"message"`
}

type message struct {
	FID     string            `json:"fid"`
	Data    map[string]string `json:"data,omitempty"`
	Android *androidConfig    `json:"android,omitempty"`
}

type androidConfig struct {
	Priority string `json:"priority,omitempty"`
}

func (c *Client) accessToken(ctx context.Context) (string, error) {
	c.mu.Lock()
	defer c.mu.Unlock()

	// Serialize token refreshes so concurrent sends do not stampede OAuth.
	now := time.Now()
	if c.token.Value != "" && now.Before(c.token.Expiry.Add(-1*time.Minute)) {
		return c.token.Value, nil
	}

	assertion, err := c.signedJWT(now)
	if err != nil {
		return "", err
	}
	form := url.Values{}
	form.Set("grant_type", "urn:ietf:params:oauth:grant-type:jwt-bearer")
	form.Set("assertion", assertion)

	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.serviceAcct.TokenURI, bytes.NewBufferString(form.Encode()))
	if err != nil {
		return "", err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")

	res, err := c.client.Do(req)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()

	body, err := io.ReadAll(io.LimitReader(res.Body, 64*1024))
	if err != nil {
		return "", err
	}
	if res.StatusCode < 200 || res.StatusCode >= 300 {
		return "", fmt.Errorf("oauth token status %d: %s", res.StatusCode, string(body))
	}

	var tokenResponse struct {
		AccessToken string `json:"access_token"`
		ExpiresIn   int    `json:"expires_in"`
	}
	if err := json.Unmarshal(body, &tokenResponse); err != nil {
		return "", fmt.Errorf("parse oauth token: %w", err)
	}
	if tokenResponse.AccessToken == "" {
		return "", fmt.Errorf("oauth token response did not include access_token")
	}
	if tokenResponse.ExpiresIn <= 0 {
		tokenResponse.ExpiresIn = 3600
	}

	c.token = accessToken{
		Value:  tokenResponse.AccessToken,
		Expiry: now.Add(time.Duration(tokenResponse.ExpiresIn) * time.Second),
	}
	return c.token.Value, nil
}

func (c *Client) signedJWT(now time.Time) (string, error) {
	header, err := encodeJSON(map[string]string{
		"alg": "RS256",
		"typ": "JWT",
		"kid": c.serviceAcct.PrivateKeyID,
	})
	if err != nil {
		return "", err
	}
	claims, err := encodeJSON(map[string]any{
		"iss":   c.serviceAcct.ClientEmail,
		"scope": firebaseMessagingScope,
		"aud":   c.serviceAcct.TokenURI,
		"iat":   now.Unix(),
		"exp":   now.Add(time.Hour).Unix(),
	})
	if err != nil {
		return "", err
	}
	signingInput := header + "." + claims
	digest := sha256.Sum256([]byte(signingInput))
	sig, err := rsa.SignPKCS1v15(rand.Reader, c.privateKey, crypto.SHA256, digest[:])
	if err != nil {
		return "", err
	}
	return signingInput + "." + base64.RawURLEncoding.EncodeToString(sig), nil
}

func encodeJSON(v any) (string, error) {
	b, err := json.Marshal(v)
	if err != nil {
		return "", err
	}
	return base64.RawURLEncoding.EncodeToString(b), nil
}

func parsePrivateKey(privateKey string) (*rsa.PrivateKey, error) {
	block, _ := pem.Decode([]byte(privateKey))
	if block == nil {
		return nil, fmt.Errorf("service account: private_key is not PEM encoded")
	}

	key, err := x509.ParsePKCS8PrivateKey(block.Bytes)
	if err != nil {
		pkcs1, pkcs1Err := x509.ParsePKCS1PrivateKey(block.Bytes)
		if pkcs1Err == nil {
			return pkcs1, nil
		}
		return nil, fmt.Errorf("parse service account private key: %w", err)
	}
	rsaKey, ok := key.(*rsa.PrivateKey)
	if !ok {
		return nil, fmt.Errorf("service account private key is not RSA")
	}
	return rsaKey, nil
}

type apiError struct {
	Status  string
	Message string
	Codes   []string
}

func (e apiError) String() string {
	if e.Message == "" && e.Status == "" {
		return "unknown fcm error"
	}
	if len(e.Codes) == 0 {
		return fmt.Sprintf("%s %s", e.Status, e.Message)
	}
	return fmt.Sprintf("%s %s (%v)", e.Status, e.Message, e.Codes)
}

func parseAPIError(body []byte) apiError {
	var raw struct {
		Error struct {
			Status  string `json:"status"`
			Message string `json:"message"`
			Details []struct {
				Type      string `json:"@type"`
				ErrorCode string `json:"errorCode"`
			} `json:"details"`
		} `json:"error"`
	}
	if err := json.Unmarshal(body, &raw); err != nil {
		return apiError{Message: string(body)}
	}

	err := apiError{Status: raw.Error.Status, Message: raw.Error.Message}
	for _, d := range raw.Error.Details {
		if d.ErrorCode != "" {
			err.Codes = append(err.Codes, d.ErrorCode)
		}
	}
	return err
}

func isRejectedError(err apiError) bool {
	for _, code := range err.Codes {
		switch code {
		case "UNREGISTERED":
			return true
		}
	}
	switch err.Status {
	case "UNREGISTERED", "NOT_FOUND":
		return true
	}
	return false
}

func dataPayloadSize(data map[string]string) int {
	size := 0
	for key, value := range data {
		size += len(key) + len(value)
	}
	return size
}
