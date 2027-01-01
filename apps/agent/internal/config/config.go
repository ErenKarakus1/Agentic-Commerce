package config

import (
	"log"
	"os"
)

type Config struct {
	HTTPAddress        string
	OpenAIAPIKey       string
	OpenAIModel        string
	EcommerceBaseURL   string
	PaymentProviderURL string
	PaymentAgentToken  string
	AgentAPIKey        string
	AgentID            string
	DatabaseURL        string
}

func LoadConfig() Config {
	return Config{
		HTTPAddress:        envOrDefault("HTTP_ADDR", ":8082"),
		OpenAIAPIKey:       os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:        envOrDefault("OPENAI_MODEL", "gpt-6.1-terra"),
		EcommerceBaseURL:   envOrDefault("ECOMMERCE_BASE_URL", "http://localhost:8080"),
		PaymentProviderURL: envOrDefault("PAYMENT_PROVIDER_URL", "http://localhost:8081"),
		PaymentAgentToken:  os.Getenv("PAYMENT_AGENT_TOKEN"),
		AgentAPIKey:        os.Getenv("AGENT_API_KEY"),
		AgentID:            requiredEnv("AGENT_ID"),
		DatabaseURL:        requiredEnv("DATABASE_URL"),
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
