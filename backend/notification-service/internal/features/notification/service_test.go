package notification

import (
	"strings"
	"testing"

	"github.com/accessflow/access-management/backend/notification-service/internal/core/domain"
)

func TestStatusMessage(t *testing.T) {
	message := statusMessage(&domain.AccessRequest{
		ID: "AR-2026-00001", EmployeeName: "Demo Employee", Status: domain.StatusApproved,
		DecisionBy: "approver@example.com", ApproverName: "Demo Approver", DecisionComment: "Approved for project",
	})
	for _, expected := range []string{"AR-2026-00001", "Demo Employee", "согласована", "Demo Approver", "Approved for project"} {
		if !strings.Contains(message, expected) {
			t.Fatalf("message does not contain %q:\n%s", expected, message)
		}
	}
}

func TestStatusMessageRejected(t *testing.T) {
	message := statusMessage(&domain.AccessRequest{ID: "AR-1", Status: domain.StatusRejected})
	if !strings.Contains(message, "отклонена") {
		t.Fatalf("unexpected message: %s", message)
	}
}
