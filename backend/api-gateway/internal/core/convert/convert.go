package convert

import (
	"github.com/accessflow/access-management/backend/api-gateway/gen/access/v1"
	"github.com/accessflow/access-management/backend/api-gateway/internal/core/domain"
)

// FromUser converts the gateway auth profile into the local domain model.
func FromUser(pb *accessv1.User) domain.User {
	if pb == nil {
		return domain.User{}
	}
	return domain.User{
		Name:           pb.GetName(),
		Email:          pb.GetEmail(),
		FullName:       pb.GetFullName(),
		Roles:          pb.GetRoles(),
		TelegramUserID: pb.GetTelegramUserId(),
		TelegramChatID: pb.GetTelegramChatId(),
		TelegramLinked: pb.GetTelegramLinked(),
		Enabled:        pb.GetEnabled(),
	}
}
