package erpnext

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
)

const (
	userProfileMethod = "access_management.access_management.api.access_requests.get_user_profile"
	userListMethod    = "access_management.access_management.api.access_requests.list_users_for_integration"
	userUpsertMethod  = "access_management.access_management.api.access_requests.upsert_user"
)

type profileUser struct {
	Name           string   `json:"name"`
	Email          string   `json:"email"`
	FullName       string   `json:"full_name"`
	Enabled        bool     `json:"enabled"`
	Roles          []string `json:"roles"`
	TelegramUserID string   `json:"telegram_user_id"`
	TelegramChatID string   `json:"telegram_chat_id"`
}

func (c *Client) GetUser(ctx context.Context, name string) (domain.User, error) {
	var env methodEnvelope
	if err := c.request(ctx, http.MethodPost, "/api/method/"+userProfileMethod, nil, map[string]string{
		"user": name,
	}, &env, requestOptions{auth: true, integration: true, retry: true, timeout: 15 * time.Second}); err != nil {
		return domain.User{}, err
	}
	var result struct {
		Success bool        `json:"success"`
		Code    string      `json:"code"`
		Message string      `json:"message"`
		User    profileUser `json:"user"`
	}
	if err := json.Unmarshal(env.Message, &result); err != nil {
		return domain.User{}, fmt.Errorf("decode user profile: %w", err)
	}
	if !result.Success {
		status := http.StatusBadGateway
		if result.Code == "NOT_FOUND" {
			status = http.StatusNotFound
		}
		return domain.User{}, &APIError{Status: status, Code: result.Code, Message: result.Message}
	}
	return mapProfile(result.User), nil
}

// getUserWithClient is used after the cookie-based login. It delegates the
// profile/roles lookup to the same integration-token-protected method, so the
// cookie session is used only to prove the credentials.
func (c *Client) getUserWithClient(ctx context.Context, _ *http.Client, name string) (domain.User, error) {
	return c.GetUser(ctx, name)
}

func (c *Client) ListUsers(ctx context.Context, search string) ([]domain.User, error) {
	var env methodEnvelope
	if err := c.request(ctx, http.MethodPost, "/api/method/"+userListMethod, nil, map[string]string{
		"search": strings.TrimSpace(search),
	}, &env, requestOptions{auth: true, integration: true, retry: true, timeout: 20 * time.Second}); err != nil {
		return nil, err
	}
	var result struct {
		Success bool          `json:"success"`
		Code    string        `json:"code"`
		Message string        `json:"message"`
		Users   []profileUser `json:"users"`
	}
	if err := json.Unmarshal(env.Message, &result); err != nil {
		return nil, fmt.Errorf("decode user list: %w", err)
	}
	if !result.Success {
		return nil, &APIError{Status: http.StatusBadGateway, Code: result.Code, Message: result.Message}
	}
	users := make([]domain.User, 0, len(result.Users))
	for _, profile := range result.Users {
		users = append(users, mapProfile(profile))
	}
	return users, nil
}

func (c *Client) UpsertUser(ctx context.Context, user domain.User, password string) (domain.User, error) {
	body := map[string]any{
		"email":            strings.TrimSpace(user.Email),
		"full_name":        strings.TrimSpace(user.FullName),
		"password":         password,
		"roles":            user.Roles,
		"telegram_user_id": user.TelegramUserID,
		"telegram_chat_id": user.TelegramChatID,
		"enabled":          user.Enabled,
	}
	var env methodEnvelope
	if err := c.request(ctx, http.MethodPost, "/api/method/"+userUpsertMethod, nil, body, &env,
		requestOptions{auth: true, integration: true, retry: false, timeout: 30 * time.Second}); err != nil {
		return domain.User{}, err
	}
	var result struct {
		Success bool        `json:"success"`
		Code    string      `json:"code"`
		Message string      `json:"message"`
		User    profileUser `json:"user"`
	}
	if err := json.Unmarshal(env.Message, &result); err != nil {
		return domain.User{}, fmt.Errorf("decode upserted user: %w", err)
	}
	if !result.Success {
		status := http.StatusBadGateway
		switch result.Code {
		case "VALIDATION":
			status = http.StatusUnprocessableEntity
		case "FORBIDDEN":
			status = http.StatusForbidden
		}
		return domain.User{}, &APIError{Status: status, Code: result.Code, Message: result.Message}
	}
	return mapProfile(result.User), nil
}

func mapProfile(doc profileUser) domain.User {
	roles := doc.Roles
	if roles == nil {
		roles = []string{}
	}
	return domain.User{
		Name:           doc.Name,
		Email:          doc.Email,
		FullName:       doc.FullName,
		Roles:          roles,
		TelegramUserID: doc.TelegramUserID,
		TelegramChatID: doc.TelegramChatID,
		TelegramLinked: strings.TrimSpace(doc.TelegramUserID) != "",
		Enabled:        doc.Enabled,
	}
}
