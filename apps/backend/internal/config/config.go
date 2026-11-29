package config

import (
	"fmt"
	"os"
	"strconv"
)

const (
	defaultPort    = 8080
	defaultGinMode = "debug"
)

// ServerConfig contains validated settings for the HTTP server.
type ServerConfig struct {
	Port    int
	GinMode string
}

// Load reads and validates the HTTP server settings from the environment.
func Load() (ServerConfig, error) {
	port := defaultPort
	if value := os.Getenv("PORT"); value != "" {
		parsed, err := strconv.Atoi(value)
		if err != nil || parsed < 1 || parsed > 65535 {
			return ServerConfig{}, fmt.Errorf("PORT must be an integer between 1 and 65535")
		}
		port = parsed
	}

	mode := os.Getenv("GIN_MODE")
	if mode == "" {
		mode = defaultGinMode
	}
	if mode != "debug" && mode != "release" && mode != "test" {
		return ServerConfig{}, fmt.Errorf("GIN_MODE must be debug, release, or test")
	}

	return ServerConfig{Port: port, GinMode: mode}, nil
}
