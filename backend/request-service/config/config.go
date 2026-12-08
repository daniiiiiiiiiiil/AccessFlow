// Package config is the Request Service entry point for configuration loading.
package config

import shared "github.com/accessflow/access-management/backend/request-service/pkg/config"

type Config = shared.Config

func Load() (*Config, error) {
	return shared.Load("request-service")
}
