// Package config is the Notification Service entry point for configuration loading.
package config

import shared "github.com/accessflow/access-management/backend/notification-service/pkg/config"

type Config = shared.Config

func Load() (*Config, error) {
	return shared.Load("notification-service")
}
