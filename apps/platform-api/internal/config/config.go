package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Address, AuthMode, Kubeconfig   string
	RequestTimeout, ShutdownTimeout time.Duration
	BodyLimit                       int64
}

func Load() (Config, error) {
	c := Config{Address: env("PLATFORM_API_ADDRESS", ":8080"), AuthMode: env("AUTH_MODE", "deny"), Kubeconfig: os.Getenv("PLATFORM_API_KUBECONFIG"), RequestTimeout: 10 * time.Second, ShutdownTimeout: 10 * time.Second, BodyLimit: 1 << 20}
	if c.AuthMode != "development" && c.AuthMode != "deny" {
		return c, fmt.Errorf("AUTH_MODE must be deny or development; production OIDC is not implemented")
	}
	if raw := os.Getenv("PLATFORM_API_BODY_LIMIT"); raw != "" {
		n, e := strconv.ParseInt(raw, 10, 64)
		if e != nil || n < 1024 {
			return c, fmt.Errorf("PLATFORM_API_BODY_LIMIT must be at least 1024 bytes")
		}
		c.BodyLimit = n
	}
	return c, nil
}
func env(k, d string) string {
	if v := os.Getenv(k); v != "" {
		return v
	}
	return d
}
