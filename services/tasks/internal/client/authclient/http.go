package authclient

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"time"
)

type Client struct {
	baseURL    string
	httpClient *http.Client
}

func New(baseURL string) *Client {
	return &Client{
		baseURL: baseURL,
		httpClient: &http.Client{
			Timeout: 5 * time.Second,
		},
	}
}

type verifyResponse struct {
	Valid   bool   `json:"valid"`
	Subject string `json:"subject"`
	Error   string `json:"error"`
}

// Verify РїСЂРѕРІРµСЂСЏРµС‚ Р°СѓС‚РµРЅС‚РёС„РёРєР°С†РёСЋ С‡РµСЂРµР· Auth service.
// РџРѕРґРґРµСЂР¶РёРІР°РµС‚ РґРІР° СЂРµР¶РёРјР°: Р»РёР±Рѕ Bearer-С‚РѕРєРµРЅ (РєР°Рє РІ РџР— 5), Р»РёР±Рѕ session cookie (РџР— 6).
// Р•СЃР»Рё РїРµСЂРµРґР°РЅ token вЂ” С€Р»С‘Рј Authorization. Р•СЃР»Рё sessionCookie вЂ” РїСЂРѕР±СЂР°СЃС‹РІР°РµРј cookie.
func (c *Client) Verify(ctx context.Context, token, sessionCookie, requestID string) (string, error) {
	ctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()

	req, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/v1/auth/verify", nil)
	if err != nil {
		return "", fmt.Errorf("build request: %w", err)
	}

	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if sessionCookie != "" {
		req.AddCookie(&http.Cookie{Name: "session", Value: sessionCookie})
	}
	if requestID != "" {
		req.Header.Set("X-Request-ID", requestID)
	}

	resp, err := c.httpClient.Do(req)
	if err != nil {
		return "", fmt.Errorf("auth unavailable: %w", err)
	}
	defer resp.Body.Close()

	if resp.StatusCode == http.StatusUnauthorized {
		return "", ErrUnauthorized
	}
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("auth returned %d", resp.StatusCode)
	}

	var body verifyResponse
	if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
		return "", fmt.Errorf("decode response: %w", err)
	}
	return body.Subject, nil
}

// ErrUnauthorized вЂ” С‚РѕРєРµРЅ РЅРµРІР°Р»РёРґРµРЅ.
var ErrUnauthorized = fmt.Errorf("unauthorized")
