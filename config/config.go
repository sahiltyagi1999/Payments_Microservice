package config

import (
	"log"
	"os"

	"github.com/joho/godotenv"
)

type Config struct {
	RazorpayKeyID     string
	RazorpayKeySecret string
	WebhookSecret     string
	DatabaseURL       string
	Port              string
	APIKey            string
}

func Load() *Config {
	if err := godotenv.Load(); err != nil {
		log.Println("no .env file found, reading from environment")
	}

	cfg := &Config{
		RazorpayKeyID:     getEnv("RAZORPAY_KEY_ID", ""),
		RazorpayKeySecret: getEnv("RAZORPAY_KEY_SECRET", ""),
		WebhookSecret:     getEnv("WEBHOOK_SECRET", ""),
		DatabaseURL:       getEnv("DATABASE_URL", "postgres://postgres:password@localhost:5432/payments_db"),
		Port:              getEnv("PORT", "8080"),
		APIKey:            getEnv("API_KEY", ""),
	}

	cfg.validate()
	return cfg
}

func (c *Config) validate() {
	if c.RazorpayKeyID == "" {
		log.Fatal("RAZORPAY_KEY_ID is required")
	}
	if c.RazorpayKeySecret == "" {
		log.Fatal("RAZORPAY_KEY_SECRET is required")
	}
	if c.WebhookSecret == "" {
		log.Println("warning: WEBHOOK_SECRET not set, webhook signature verification disabled")
	}
	if c.APIKey == "" {
		log.Println("warning: API_KEY not set, API authentication disabled")
	}
}

func getEnv(key, defaultValue string) string {
	if value := os.Getenv(key); value != "" {
		return value
	}
	return defaultValue
}
