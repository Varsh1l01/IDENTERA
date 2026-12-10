package config

import (
	"os"
	"strconv"
	"strings"
)

type Config struct {
	HTTPPort             string
	RedisURL             string
	DeveloperServiceAddr string
	UserServiceAddr      string
	TokenServiceAddr     string
	JWTSecret            string
	Issuer               string

	// Auth rate limits (requests per 15 minutes per app + client IP).
	RegisterLimit int
	ForgotLimit   int
	LoginLimit    int

	// CORSAllowedOrigins is a list of allowed origins; ["*"] allows any origin.
	CORSAllowedOrigins []string
}

func Load() *Config {
	return &Config{
		HTTPPort:             getEnv("HTTP_PORT", "8080"),
		RedisURL:             getEnv("REDIS_URL", "localhost:6379"),
		DeveloperServiceAddr: getEnv("DEVELOPER_SERVICE_ADDR", "localhost:50051"),
		UserServiceAddr:      getEnv("USER_SERVICE_ADDR", "localhost:50053"),
		TokenServiceAddr:     getEnv("TOKEN_SERVICE_ADDR", "localhost:50052"),
		JWTSecret:            getEnv("JWT_SECRET", "dev-secret-change-in-production"),
		Issuer:               getEnv("AUTH_ISSUER", "https://auth.yourplatform.com"),
		RegisterLimit:        getEnvInt("AUTH_RL_REGISTER_PER_15M", 20),
		ForgotLimit:          getEnvInt("AUTH_RL_FORGOT_PER_15M", 5),
		LoginLimit:           getEnvInt("AUTH_RL_LOGIN_PER_15M", 50),
		CORSAllowedOrigins:   splitList(getEnv("CORS_ALLOWED_ORIGINS", "*")),
	}
}

func getEnv(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}

func getEnvInt(key string, fallback int) int {
	if v, err := strconv.Atoi(os.Getenv(key)); err == nil && v > 0 {
		return v
	}
	return fallback
}

func splitList(v string) []string {
	var out []string
	for _, part := range strings.Split(v, ",") {
		if part = strings.TrimSpace(part); part != "" {
			out = append(out, part)
		}
	}
	return out
}
