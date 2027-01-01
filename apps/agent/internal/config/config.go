package config

import (
	"github.com/google/uuid"
	"log"
	"os"
)

type Config struct {
	HTTPAddress                string
	OpenAIAPIKey               string
	OpenAIModel                string
	EcommerceBaseURL           string
	EcommerceAgentServiceKey   string
	PaymentProviderURL         string
	PaymentProviderInternalKey string
	PaymentAgentToken          string
	AgentAPIKey                string
	AgentID                    uuid.UUID
	DatabaseURL                string
}

func LoadConfig() Config {
	return Config{
		HTTPAddress:                envOrDefault("HTTP_ADDR", ":8082"),
		OpenAIAPIKey:               os.Getenv("OPENAI_API_KEY"),
		OpenAIModel:                envOrDefault("OPENAI_MODEL", "gpt-6.1-terra"),
		EcommerceBaseURL:           envOrDefault("ECOMMERCE_BASE_URL", "http://localhost:8080"),
		EcommerceAgentServiceKey:   os.Getenv("ECOMMERCE_AGENT_SERVICE_KEY"),
		PaymentProviderURL:         envOrDefault("PAYMENT_PROVIDER_URL", "http://localhost:8081"),
		PaymentProviderInternalKey: os.Getenv("PAYMENT_PROVIDER_INTERNAL_KEY"),
		PaymentAgentToken:          os.Getenv("PAYMENT_AGENT_TOKEN"),
		AgentAPIKey:                os.Getenv("AGENT_API_KEY"),
		AgentID:                    requiredUUID("AGENT_ID"),
		DatabaseURL:                requiredEnv("DATABASE_URL"),
	}
}

func requiredUUID(key string) uuid.UUID {
	value := requiredEnv(key)
	id, err := uuid.Parse(value)
	if err != nil || id == uuid.Nil {
		log.Fatalf("%s must be a non-zero UUID", key)
	}
	return id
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
