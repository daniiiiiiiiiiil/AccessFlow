package erpnext

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"log/slog"
	"net/http"
	"net/http/cookiejar"
	"net/url"
	"strings"
	"time"

	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
)

const (
	createMethod = "access_management.access_management.api.access_requests.create_access_request"
	getMethod    = "access_management.access_management.api.access_requests.get_access_request_for_flow"
	decideMethod = "access_management.access_management.api.access_requests.decide_access_request"
)

type Client struct {
	baseURL          string
	apiKey           string
	apiSecret        string
	integrationToken string
	webhookSecret    string
	httpClient       *http.Client
	log              *slog.Logger
}

type APIError struct {
	Status  int
	Code    string
	Message string
}

func (e *APIError) Error() string {
	return fmt.Sprintf("erpnext %d: %s", e.Status, e.Message)
}

func New(baseURL, apiKey, apiSecret, integrationToken, webhookSecret string, log *slog.Logger) *Client {
	return &Client{
		baseURL:          strings.TrimRight(baseURL, "/"),
		apiKey:           apiKey,
		apiSecret:        apiSecret,
		integrationToken: integrationToken,
		webhookSecret:    webhookSecret,
		httpClient: &http.Client{
			Timeout: 20 * time.Second,
		},
		log: log,
	}
}

// Login authenticates with a username/password and returns the ERPNext user
// with roles. It intentionally uses a cookie jar only for this request; the
// session id is not persisted anywhere.
func (c *Client) Login(ctx context.Context, username, password string) (domain.User, error) {
	jar, err := cookiejar.New(nil)
	if err != nil {
		return domain.User{}, fmt.Errorf("cookie jar: %w", err)
	}
	client := &http.Client{Timeout: 20 * time.Second, Jar: jar}

	form := url.Values{}
	form.Set("usr", username)
	form.Set("pwd", password)
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, c.baseURL+"/api/method/login", strings.NewReader(form.Encode()))
	if err != nil {
		return domain.User{}, err
	}
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	req.Header.Set("Accept", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return domain.User{}, fmt.Errorf("login request: %w", err)
	}
	defer resp.Body.Close()
	body, _ := io.ReadAll(io.LimitReader(resp.Body, 2<<20))
	if resp.StatusCode == http.StatusUnauthorized || resp.StatusCode == http.StatusForbidden {
		return domain.User{}, &APIError{Status: http.StatusUnauthorized, Code: "INVALID_CREDENTIALS", Message: "invalid ERPNext credentials"}
	}
	if resp.StatusCode >= 400 {
		return domain.User{}, &APIError{Status: resp.StatusCode, Code: "LOGIN_FAILED", Message: frappeError(body, resp.StatusCode)}
	}

	meReq, err := http.NewRequestWithContext(ctx, http.MethodGet, c.baseURL+"/api/method/frappe.auth.get_logged_user", nil)
	if err != nil {
		return domain.User{}, err
	}
	meReq.Header.Set("Accept", "application/json")
	meResp, err := client.Do(meReq)
	if err != nil {
		return domain.User{}, fmt.Errorf("logged user request: %w", err)
	}
	defer meResp.Body.Close()
	meBody, _ := io.ReadAll(io.LimitReader(meResp.Body, 2<<20))
	if meResp.StatusCode >= 400 {
		return domain.User{}, &APIError{Status: meResp.StatusCode, Code: "LOGIN_FAILED", Message: frappeError(meBody, meResp.StatusCode)}
	}
	var logged struct {
		Message string `json:"message"`
	}
	if err := json.Unmarshal(meBody, &logged); err != nil || logged.Message == "" {
		return domain.User{}, &APIError{Status: 502, Code: "LOGIN_FAILED", Message: "ERPNext did not return a logged-in user"}
	}

	user, err := c.getUserWithClient(ctx, client, logged.Message)
	if err != nil {
		return domain.User{}, err
	}
	return user, nil
}

func (c *Client) getHTTPClient() *http.Client {
	return c.httpClient
}

func (c *Client) request(ctx context.Context, method, path string, query url.Values, body any, out any, opts requestOptions) error {
	attempts := 1
	if opts.retry {
		attempts = 3
	}
	var lastErr error
	for attempt := 1; attempt <= attempts; attempt++ {
		if attempt > 1 {
			select {
			case <-ctx.Done():
				return ctx.Err()
			case <-time.After(time.Duration(200*(1<<(attempt-2))) * time.Millisecond):
			}
		}
		err := c.requestOnce(ctx, method, path, query, body, out, opts)
		if err == nil {
			return nil
		}
		lastErr = err
		var apiErr *APIError
		if errors.As(err, &apiErr) {
			if apiErr.Status == http.StatusTooManyRequests || apiErr.Status >= 500 {
				continue
			}
			return err
		}
		if !opts.retry {
			return err
		}
	}
	return lastErr
}

func (c *Client) requestOnce(ctx context.Context, method, path string, query url.Values, body any, out any, opts requestOptions) error {
	endpoint := c.baseURL + path
	if len(query) > 0 {
		endpoint += "?" + query.Encode()
	}
	var reader io.Reader
	if body != nil {
		raw, err := json.Marshal(body)
		if err != nil {
			return fmt.Errorf("encode erpnext request: %w", err)
		}
		reader = bytes.NewReader(raw)
	}
	req, err := http.NewRequestWithContext(ctx, method, endpoint, reader)
	if err != nil {
		return err
	}
	req.Header.Set("Accept", "application/json")
	if body != nil {
		req.Header.Set("Content-Type", "application/json")
	}
	if opts.auth {
		req.Header.Set("Authorization", "token "+c.apiKey+":"+c.apiSecret)
	}
	if c.integrationToken != "" && opts.integration {
		req.Header.Set("X-Access-Integration-Token", c.integrationToken)
	}
	client := c.getHTTPClient()
	if opts.timeout > 0 {
		reqCtx, cancel := context.WithTimeout(ctx, opts.timeout)
		defer cancel()
		req = req.WithContext(reqCtx)
	}
	resp, err := client.Do(req)
	if err != nil {
		return fmt.Errorf("erpnext request: %w", err)
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 4<<20))
	if resp.StatusCode >= 400 {
		return &APIError{Status: resp.StatusCode, Code: "ERPNEXT_ERROR", Message: frappeError(raw, resp.StatusCode)}
	}
	if out != nil && len(raw) > 0 {
		if err := json.Unmarshal(raw, out); err != nil {
			return fmt.Errorf("decode erpnext response: %w", err)
		}
	}
	return nil
}

type requestOptions struct {
	auth        bool
	integration bool
	retry       bool
	timeout     time.Duration
}

func (c *Client) Ping(ctx context.Context) error {
	var out struct {
		Message string `json:"message"`
	}
	return c.request(ctx, http.MethodGet, "/api/method/ping", nil, nil, &out, requestOptions{
		auth: true, retry: true, timeout: 8 * time.Second,
	})
}
