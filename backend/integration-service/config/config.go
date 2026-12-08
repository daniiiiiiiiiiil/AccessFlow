// Package config is the Integration Service entry point for configuration loading.
package config

import shared "github.com/accessflow/access-management/backend/integration-service/pkg/config"

type Config = shared.Config

func Load() (*Config, error) {
	return shared.Load("integration-service")
}
