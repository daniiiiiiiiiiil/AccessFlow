package auth

import (
	"testing"
	"time"

	"github.com/accessflow/access-management/backend/integration-service/internal/core/domain"
)

func TestIssueAndParse(t *testing.T) {
	manager := NewManager("01234567890123456789012345678901", "accessflow-test", time.Hour)
	token, expires, err := manager.Issue(domain.User{
		Name: "approver@example.com", Email: "approver@example.com",
		FullName: "Approver", Roles: []string{domain.RoleApprover},
	})
	if err != nil {
		t.Fatal(err)
	}
	if !expires.After(time.Now()) {
		t.Fatal("expiry must be in the future")
	}
	claims, err := manager.Parse(token)
	if err != nil {
		t.Fatal(err)
	}
	if claims.UserID != "approver@example.com" || !domain.HasRole(claims.Roles, domain.RoleApprover) {
		t.Fatalf("unexpected claims: %+v", claims)
	}
}

func TestParseRejectsWrongSecret(t *testing.T) {
	issuer := NewManager("01234567890123456789012345678901", "accessflow-test", time.Hour)
	token, _, err := issuer.Issue(domain.User{Name: "user@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	other := NewManager("abcdefghijklmnopqrstuvwxyz123456", "accessflow-test", time.Hour)
	if _, err := other.Parse(token); err == nil {
		t.Fatal("expected signature failure")
	}
}

func TestParseRejectsExpiredToken(t *testing.T) {
	manager := NewManager("01234567890123456789012345678901", "accessflow-test", -time.Minute)
	token, _, err := manager.Issue(domain.User{Name: "user@example.com"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := manager.Parse(token); err == nil {
		t.Fatal("expected expired token error")
	}
}
