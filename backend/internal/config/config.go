// Package config loads process configuration shared by the backend services.
package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"github.com/joho/godotenv"
)

// Config contains shared process configuration loaded from HYPERLLM_* variables.
type Config struct {
	Env            string
	GatewayAddress string
	AdminAddress   string
	ConsoleAddress string
	PostgresDSN    string
	AutoMigrate    bool
}

// Load reads the nearest .env file without replacing existing environment values.
func Load() (Config, error) {
	directory, err := os.Getwd()
	if err != nil {
		return Config{}, fmt.Errorf("get working directory: %w", err)
	}

	for {
		err = godotenv.Load(filepath.Join(directory, ".env"))
		if err == nil {
			break
		}
		if !errors.Is(err, os.ErrNotExist) {
			return Config{}, fmt.Errorf("load environment file %q: invalid or unreadable file", filepath.Join(directory, ".env"))
		}

		parent := filepath.Dir(directory)
		if parent == directory {
			break
		}
		directory = parent
	}

	envName := getEnvOrDefault("HYPERLLM_ENV", "local")
	if strings.ContainsAny(envName, ": \t\r\n") {
		return Config{}, fmt.Errorf("invalid HYPERLLM_ENV: must not contain colons or whitespace")
	}

	autoMigrate, err := getBoolEnvOrDefault("HYPERLLM_AUTO_MIGRATE", false)
	if err != nil {
		return Config{}, err
	}

	return Config{
		Env:            envName,
		GatewayAddress: getEnvOrDefault("HYPERLLM_GATEWAY_ADDR", ":8080"),
		AdminAddress:   getEnvOrDefault("HYPERLLM_ADMIN_ADDR", ":8081"),
		ConsoleAddress: getEnvOrDefault("HYPERLLM_CONSOLE_ADDR", ":8082"),
		PostgresDSN:    strings.TrimSpace(os.Getenv("HYPERLLM_POSTGRES_DSN")),
		AutoMigrate:    autoMigrate,
	}, nil
}

func getEnvOrDefault(key, fallback string) string {
	if value := strings.TrimSpace(os.Getenv(key)); value != "" {
		return value
	}
	return fallback
}

func getBoolEnvOrDefault(key string, fallback bool) (bool, error) {
	raw := strings.TrimSpace(os.Getenv(key))
	if raw == "" {
		return fallback, nil
	}
	parsed, err := strconv.ParseBool(raw)
	if err != nil {
		return false, fmt.Errorf("invalid %s: must be a boolean", key)
	}
	return parsed, nil
}
