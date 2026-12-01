// Package platform holds cross-cutting infrastructure shared by every module:
// config, DB pools, HTTP helpers. Business code never lives here.
package platform

import (
	"fmt"
	"os"
	"strconv"
)

type Config struct {
	HTTPAddr         string
	PGHost           string
	PGPort           string
	PGDatabase       string
	PGOwnerUser      string // runs migrations; owns every schema
	PGOwnerPassword  string
	PGAppPassword    string // password shared by the per-module <module>_app roles
	PaymentFailRate  float64
	PaymentLatencyMS int
}

// LoadConfig fails fast: a missing secret must stop startup, not surface as a 3am auth error.
func LoadConfig() (Config, error) {
	c := Config{
		HTTPAddr:        getenv("HTTP_ADDR", ":8080"),
		PGHost:          getenv("PG_HOST", "localhost"),
		PGPort:          getenv("PG_PORT", "5432"),
		PGDatabase:      getenv("PG_DATABASE", "minipc"),
		PGOwnerUser:     getenv("PG_OWNER_USER", "minipc"),
		PGOwnerPassword: os.Getenv("PG_OWNER_PASSWORD"),
		PGAppPassword:   os.Getenv("PG_APP_PASSWORD"),
	}
	var err error
	if c.PaymentFailRate, err = strconv.ParseFloat(getenv("PAYMENT_FAIL_RATE", "0"), 64); err != nil {
		return c, fmt.Errorf("PAYMENT_FAIL_RATE: %w", err)
	}
	if c.PaymentLatencyMS, err = strconv.Atoi(getenv("PAYMENT_LATENCY_MS", "0")); err != nil {
		return c, fmt.Errorf("PAYMENT_LATENCY_MS: %w", err)
	}
	if c.PGOwnerPassword == "" || c.PGAppPassword == "" {
		return c, fmt.Errorf("PG_OWNER_PASSWORD and PG_APP_PASSWORD are required")
	}
	return c, nil
}

func getenv(k, def string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return def
}
