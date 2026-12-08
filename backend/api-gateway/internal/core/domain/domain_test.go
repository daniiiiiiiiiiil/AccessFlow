package domain

import (
	"errors"
	"testing"
	"time"
)

func validInput() CreateInput {
	return CreateInput{
		Employee:  "employee@example.com",
		Requester: "requester@example.com",
		Approver:  "approver@example.com",
		Services:  []string{"JIRA", "GITLAB"},
		Reason:    "Need access for the onboarding project",
		StartDate: "2026-12-08",
		EndDate:   "2027-01-08",
	}
}

func TestValidateCreate(t *testing.T) {
	now := time.Date(2026, 12, 7, 12, 0, 0, 0, time.UTC)
	in := validInput()
	got, err := ValidateCreate(in, now)
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}
	if len(got.Services) != 2 {
		t.Fatalf("expected 2 services, got %d", len(got.Services))
	}
}

func TestValidateCreateRejectsSelfApproval(t *testing.T) {
	in := validInput()
	in.Approver = in.Requester
	_, err := ValidateCreate(in, time.Now())
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Code != "SELF_APPROVAL" {
		t.Fatalf("expected SELF_APPROVAL, got %v", err)
	}
}

func TestValidateCreateRejectsDateOrder(t *testing.T) {
	in := validInput()
	in.StartDate = "2027-02-01"
	in.EndDate = "2027-01-01"
	_, err := ValidateCreate(in, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Field != "end_date" {
		t.Fatalf("expected end_date validation, got %v", err)
	}
}

func TestValidateCreateDeduplicatesServices(t *testing.T) {
	in := validInput()
	in.Services = []string{"JIRA", "JIRA", "EMAIL"}
	got, err := ValidateCreate(in, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	if err != nil {
		t.Fatal(err)
	}
	if len(got.Services) != 2 {
		t.Fatalf("expected deduplicated services, got %v", got.Services)
	}
}

func TestValidateCreateRejectsWeakReason(t *testing.T) {
	in := validInput()
	in.Reason = "no"
	_, err := ValidateCreate(in, time.Date(2026, 12, 7, 0, 0, 0, 0, time.UTC))
	var validation *ValidationError
	if !errors.As(err, &validation) || validation.Code != "TOO_SHORT" {
		t.Fatalf("expected TOO_SHORT, got %v", err)
	}
}

func TestCanView(t *testing.T) {
	request := &AccessRequest{Requester: "requester@example.com", Approver: "approver@example.com"}
	cases := []struct {
		name   string
		viewer string
		roles  []string
		want   bool
	}{
		{"requester sees own", "requester@example.com", []string{RoleRequester}, true},
		{"approver sees assigned", "approver@example.com", []string{RoleApprover}, true},
		{"approver cannot see foreign", "other@example.com", []string{RoleApprover}, false},
		{"admin sees all", "admin@example.com", []string{RoleAdmin}, true},
		{"guest denied", "", nil, false},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if got := CanView(request, tc.viewer, tc.roles); got != tc.want {
				t.Fatalf("CanView()=%v, want %v", got, tc.want)
			}
		})
	}
}

func TestNormalizeDecision(t *testing.T) {
	for _, value := range []string{"approve", "APPROVED", "accept"} {
		if got, err := NormalizeDecision(value); err != nil || got != "approve" {
			t.Fatalf("NormalizeDecision(%q)=%q,%v", value, got, err)
		}
	}
	for _, value := range []string{"reject", "Rejected", "decline"} {
		if got, err := NormalizeDecision(value); err != nil || got != "reject" {
			t.Fatalf("NormalizeDecision(%q)=%q,%v", value, got, err)
		}
	}
	if _, err := NormalizeDecision("maybe"); err == nil {
		t.Fatal("expected invalid decision error")
	}
}
