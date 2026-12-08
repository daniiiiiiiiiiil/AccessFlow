// Package config is the API Gateway entry point for configuration loading.
// Shared parsing and validation lives in pkg/config so every service uses one
// contract.
package config

import (
	shared "github.com/accessflow/access-management/backend/api-gateway/pkg/config"
)

type Config = shared.Config

func Load() (*Config, error) {
	return shared.Load("api-gateway")
}
