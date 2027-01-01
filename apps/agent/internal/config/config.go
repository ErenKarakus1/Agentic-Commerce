package config

import "os"

type Config struct {
	HTTPAddress      string
	OpenAIAPIKey     string
	OpenAIModel      string
	EcommerceBaseURL string
}

func LoadConfig() Config {
	return Config{
		HTTPAddress:      envOrDefault("HTTP_ADDR", ":8082"),
		OpenAIAPIKey:     os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:      envOrDefault("OPENAI_MODEL", "gpt-6.1-terra"),
		EcommerceBaseURL: envOrDefault("ECOMMERCE_BASE_URL", "http://localhost:8080"),
	}
}

func envOrDefault(key, fallback string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return fallback
}
