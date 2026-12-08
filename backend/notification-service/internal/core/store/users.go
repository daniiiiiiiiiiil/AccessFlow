package store

import (
	"context"
	"fmt"
	"strings"

	"github.com/accessflow/access-management/backend/notification-service/internal/core/domain"
)

func (s *Store) UpsertUsers(ctx context.Context, users []domain.User) error {
	if len(users) == 0 {
		return nil
	}
	batch := &pgxBatch{}
	for _, u := range users {
		roles := u.Roles
		if roles == nil {
			roles = []string{}
		}
		batch.queue(`
			INSERT INTO users (name, email, full_name, enabled, roles, telegram_user_id, telegram_chat_id, synced_at)
			VALUES ($1,$2,$3,$4,$5,$6,$7,now())
			ON CONFLICT (name) DO UPDATE SET
				email=EXCLUDED.email,
				full_name=EXCLUDED.full_name,
				enabled=EXCLUDED.enabled,
				roles=EXCLUDED.roles,
				telegram_user_id=EXCLUDED.telegram_user_id,
				telegram_chat_id=EXCLUDED.telegram_chat_id,
				synced_at=now()`,
			u.Name, u.Email, u.FullName, u.Enabled, roles, nullString(u.TelegramUserID), nullString(u.TelegramChatID))
	}
	return s.execBatch(ctx, batch)
}

func (s *Store) UpsertServices(ctx context.Context, services []domain.Service) error {
	if len(services) == 0 {
		return nil
	}
	batch := &pgxBatch{}
	for _, svc := range services {
		batch.queue(`
			INSERT INTO access_services (code, name, category, active, synced_at)
			VALUES ($1,$2,$3,$4,now())
			ON CONFLICT (code) DO UPDATE SET
				name=EXCLUDED.name,
				category=EXCLUDED.category,
				active=EXCLUDED.active,
				synced_at=now()`,
			svc.Code, svc.Name, svc.Category, svc.Active)
	}
	return s.execBatch(ctx, batch)
}

func (s *Store) ListUsers(ctx context.Context, search, role string, page, pageSize int) ([]domain.User, int64, error) {
	if page < 1 {
		page = 1
	}
	if pageSize < 1 || pageSize > 100 {
		pageSize = 25
	}
	accessRoles := []string{domain.RoleRequester, domain.RoleApprover, domain.RoleAdmin, domain.RoleIntegration}
	where := []string{"enabled = true", "roles && $1::text[]"}
	args := []any{accessRoles}
	next := 2
	if strings.TrimSpace(search) != "" {
		where = append(where, fmt.Sprintf("(full_name ILIKE $%d OR email ILIKE $%d)", next, next))
		args = append(args, "%"+strings.TrimSpace(search)+"%")
		next++
	}
	if strings.TrimSpace(role) != "" {
		where = append(where, fmt.Sprintf("$%d = ANY(roles)", next))
		args = append(args, strings.TrimSpace(role))
		next++
	}
	condition := strings.Join(where, " AND ")

	var total int64
	if err := s.pool.QueryRow(ctx, "SELECT count(*) FROM users WHERE "+condition, args...).Scan(&total); err != nil {
		return nil, 0, fmt.Errorf("count users: %w", err)
	}

	args = append(args, pageSize, (page-1)*pageSize)
	rows, err := s.pool.Query(ctx, fmt.Sprintf(`
		SELECT name, email, full_name, enabled, roles, coalesce(telegram_user_id,''), coalesce(telegram_chat_id,'')
		FROM users WHERE %s
		ORDER BY full_name, name
		LIMIT $%d OFFSET $%d`, condition, next, next+1), args...)
	if err != nil {
		return nil, 0, fmt.Errorf("list users: %w", err)
	}
	defer rows.Close()
	users := make([]domain.User, 0)
	for rows.Next() {
		var u domain.User
		if err := rows.Scan(&u.Name, &u.Email, &u.FullName, &u.Enabled, &u.Roles, &u.TelegramUserID, &u.TelegramChatID); err != nil {
			return nil, 0, err
		}
		u.TelegramLinked = u.TelegramUserID != ""
		users = append(users, u)
	}
	return users, total, rows.Err()
}

func (s *Store) GetUser(ctx context.Context, name string) (domain.User, error) {
	var u domain.User
	err := s.pool.QueryRow(ctx, `
		SELECT name, email, full_name, enabled, roles, coalesce(telegram_user_id,''), coalesce(telegram_chat_id,'')
		FROM users WHERE name=$1`, name).
		Scan(&u.Name, &u.Email, &u.FullName, &u.Enabled, &u.Roles, &u.TelegramUserID, &u.TelegramChatID)
	if err != nil {
		return domain.User{}, err
	}
	u.TelegramLinked = u.TelegramUserID != ""
	return u, nil
}

func (s *Store) ListServices(ctx context.Context) ([]domain.Service, error) {
	rows, err := s.pool.Query(ctx, `SELECT code, name, category, active FROM access_services ORDER BY name`)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := make([]domain.Service, 0)
	for rows.Next() {
		var svc domain.Service
		if err := rows.Scan(&svc.Code, &svc.Name, &svc.Category, &svc.Active); err != nil {
			return nil, err
		}
		out = append(out, svc)
	}
	return out, rows.Err()
}

func nullString(value string) any {
	if strings.TrimSpace(value) == "" {
		return nil
	}
	return value
}
