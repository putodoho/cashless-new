package config

import (
	"errors"
	"fmt"
	"os"
	"strconv"
	"strings"
	"time"
)

type Config struct {
	DatabaseURL    string
	JWTSecret      string
	JWTExpiration  time.Duration
	Port           string
	AllowedOrigins []string
	TrustedProxies []string
	AdminUsername  string
	AdminPassword  string
}

// Load falha em vez de usar valores inseguros por omissão.
func Load() (*Config, error) {
	c := &Config{
		DatabaseURL:    os.Getenv("DATABASE_URL"),
		JWTSecret:      os.Getenv("JWT_SECRET"),
		Port:           getEnv("PORT", "8089"),
		AllowedOrigins: list("ALLOWED_ORIGINS"),
		TrustedProxies: list("TRUSTED_PROXIES"),
		AdminUsername:  os.Getenv("ADMIN_USERNAME"),
		AdminPassword:  os.Getenv("ADMIN_PASSWORD"),
	}
	if c.DatabaseURL == "" {
		return nil, errors.New("DATABASE_URL é obrigatório")
	}
	if len(c.JWTSecret) < 32 {
		return nil, errors.New("JWT_SECRET deve ter pelo menos 32 caracteres")
	}
	hours, err := strconv.Atoi(getEnv("JWT_EXPIRATION_HOURS", "12"))
	if err != nil || hours < 1 {
		return nil, fmt.Errorf("JWT_EXPIRATION_HOURS inválido")
	}
	c.JWTExpiration = time.Duration(hours) * time.Hour
	return c, nil
}

func getEnv(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}

func list(key string) []string {
	var out []string
	for _, v := range strings.Split(os.Getenv(key), ",") {
		if v = strings.TrimSpace(v); v != "" {
			out = append(out, v)
		}
	}
	return out
}
