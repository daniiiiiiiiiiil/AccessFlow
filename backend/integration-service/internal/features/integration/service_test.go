package integration

import (
	"testing"
	"time"
)

func TestSecureEqual(t *testing.T) {
	if !secureEqual("token", "token") {
		t.Fatal("equal values must match")
	}
	if secureEqual("token", "other") || secureEqual("", "") {
		t.Fatal("empty or different values must not match")
	}
}

func TestBackoff(t *testing.T) {
	if got := backoff(1); got < 5*time.Second {
		t.Fatalf("unexpected backoff: %v", got)
	}
	if got := backoff(20); got != 15*time.Minute {
		t.Fatalf("backoff should be capped, got %v", got)
	}
}
