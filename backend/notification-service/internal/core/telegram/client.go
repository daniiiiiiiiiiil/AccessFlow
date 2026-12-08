package telegram

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strings"
	"time"
)

type Client struct {
	token   string
	baseURL string
	http    *http.Client
}

type APIError struct {
	Status      int
	Code        int
	Description string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("telegram %d/%d: %s", e.Status, e.Code, e.Description)
}

func New(token string) *Client {
	return &Client{
		token:   strings.TrimSpace(token),
		baseURL: "https://api.telegram.org",
		http:    &http.Client{Timeout: 12 * time.Second},
	}
}

func (c *Client) Enabled() bool { return c.token != "" }

func (c *Client) SendMessage(ctx context.Context, chatID, text string) (int64, error) {
	if !c.Enabled() {
		return 0, fmt.Errorf("telegram bot token is not configured")
	}
	if strings.TrimSpace(chatID) == "" {
		return 0, fmt.Errorf("telegram chat id is empty")
	}
	payload := map[string]any{
		"chat_id":                  chatID,
		"text":                     text,
		"disable_web_page_preview": true,
	}
	body, err := json.Marshal(payload)
	if err != nil {
		return 0, err
	}
	url := c.baseURL + "/bot" + c.token + "/sendMessage"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return 0, err
	}
	req.Header.Set("Content-Type", "application/json")
	resp, err := c.http.Do(req)
	if err != nil {
		return 0, fmt.Errorf("telegram request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 1<<20))
	var result struct {
		OK          bool   `json:"ok"`
		Description string `json:"description"`
		ErrorCode   int    `json:"error_code"`
		Result      struct {
			MessageID int64 `json:"message_id"`
		} `json:"result"`
	}
	if err := json.Unmarshal(raw, &result); err != nil {
		return 0, fmt.Errorf("telegram response: %w", err)
	}
	if !result.OK {
		return 0, &APIError{Status: resp.StatusCode, Code: result.ErrorCode, Description: result.Description}
	}
	return result.Result.MessageID, nil
}
