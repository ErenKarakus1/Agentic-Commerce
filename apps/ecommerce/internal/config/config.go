package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	DatabaseURL string
	HTTPAddress string
}

func LoadConfig() Config {
	_ = godotenv.Load()

	return Config{
		DatabaseURL: requiredEnv("DATABASE_URL"),
		HTTPAddress: envOrDefault("HTTP_ADDR", ":8080"),
	}
}

func requiredEnv(key string) string {
	value := os.Getenv(key)
	if value == "" {
		log.Fatalf("%s is not set", key)
	}
	return value
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
