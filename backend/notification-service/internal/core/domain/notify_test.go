package domain

import "testing"

func TestIsFinal(t *testing.T) {
	for _, status := range []string{StatusApproved, StatusRejected} {
		request := &AccessRequest{Status: status}
		if !request.IsFinal() {
			t.Fatalf("%s should be final", status)
		}
	}
	request := &AccessRequest{Status: StatusPending}
	if request.IsFinal() {
		t.Fatal("Pending must not be final")
	}
}
