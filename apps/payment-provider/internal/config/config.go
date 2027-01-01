package config

import (
	"log"
	"os"
	"strconv"
)

type Config struct {
	HTTPAddress                string
	RedisAddress               string
	RedisPassword              string
	RedisDB                    int
	PaymentAdminKey            string
	PaymentProviderInternalKey string
	DatabaseURL                string
	EcommerceBaseURL           string
	EcommercePaymentServiceKey string
}

func LoadConfig() Config {
	db, err := strconv.Atoi(envOrDefault("REDIS_DB", "0"))
	if err != nil || db < 0 {
		log.Fatal("REDIS_DB must be a nonnegative integer")
	}
	return Config{
		HTTPAddress:                envOrDefault("HTTP_ADDR", ":8081"),
		RedisAddress:               envOrDefault("REDIS_ADDR", "localhost:6379"),
		RedisPassword:              os.Getenv("REDIS_PASSWORD"),
		RedisDB:                    db,
		PaymentAdminKey:            os.Getenv("PAYMENT_ADMIN_KEY"),
		PaymentProviderInternalKey: os.Getenv("PAYMENT_PROVIDER_INTERNAL_KEY"),
		DatabaseURL:                requiredEnv("DATABASE_URL"),
		EcommerceBaseURL:           envOrDefault("ECOMMERCE_BASE_URL", "http://localhost:8080"),
		EcommercePaymentServiceKey: os.Getenv("ECOMMERCE_PAYMENT_SERVICE_KEY"),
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
