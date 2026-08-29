package config

import (
	"fmt"
	"os"
	"strconv"
	"time"
)

type Config struct {
	Address, AuthMode, Kubeconfig   string
	TenantWriteMode                 string
	GitHubAPIURL                    string
	GitOpsRepositoryOwner           string
	GitOpsRepositoryName            string
	GitOpsDefaultBranch             string
	GitOpsTenantRoot                string
	GitHubTokenFile                 string
	GitHubDevelopmentToken          string
	EventStoreMode                  string
	EventDatabaseURL                string
	RequestTimeout, ShutdownTimeout time.Duration
	EventQueryTimeout               time.Duration
	EventDatabaseLifetime           time.Duration
	EventDatabaseMaxOpen            int
	EventDatabaseMaxIdle            int
	BodyLimit                       int64
}

func Load() (Config, error) {
	c := Config{Address: env("PLATFORM_API_ADDRESS", ":8080"), AuthMode: env("AUTH_MODE", "deny"), Kubeconfig: os.Getenv("PLATFORM_API_KUBECONFIG"), TenantWriteMode: os.Getenv("TENANT_WRITE_MODE"), GitHubAPIURL: env("GITHUB_API_URL", "https://api.github.com"), GitOpsRepositoryOwner: os.Getenv("GITOPS_REPOSITORY_OWNER"), GitOpsRepositoryName: os.Getenv("GITOPS_REPOSITORY_NAME"), GitOpsDefaultBranch: env("GITOPS_REPOSITORY_DEFAULT_BRANCH", "main"), GitOpsTenantRoot: env("GITOPS_TENANT_ROOT", "tenants"), GitHubTokenFile: os.Getenv("GITHUB_TOKEN_FILE"), GitHubDevelopmentToken: os.Getenv("GITHUB_DEVELOPMENT_TOKEN"), EventStoreMode: os.Getenv("EVENT_STORE_MODE"), EventDatabaseURL: os.Getenv("EVENT_DATABASE_URL"), RequestTimeout: 10 * time.Second, ShutdownTimeout: 10 * time.Second, EventQueryTimeout: 5 * time.Second, EventDatabaseLifetime: 30 * time.Minute, EventDatabaseMaxOpen: 10, EventDatabaseMaxIdle: 5, BodyLimit: 1 << 20}
	if c.AuthMode != "development" && c.AuthMode != "deny" {
		return c, fmt.Errorf("AUTH_MODE must be deny or development; production OIDC is not implemented")
	}
	if c.TenantWriteMode != "gitops" && c.TenantWriteMode != "direct" {
		return c, fmt.Errorf("TENANT_WRITE_MODE must be explicitly set to gitops or direct")
	}
	if c.TenantWriteMode == "direct" && c.AuthMode != "development" {
		return c, fmt.Errorf("TENANT_WRITE_MODE=direct requires AUTH_MODE=development")
	}
	if c.TenantWriteMode == "gitops" {
		if c.GitOpsRepositoryOwner == "" || c.GitOpsRepositoryName == "" {
			return c, fmt.Errorf("GitOps repository owner and name are required")
		}
		if c.GitHubTokenFile == "" && !(c.AuthMode == "development" && c.GitHubDevelopmentToken != "") {
			return c, fmt.Errorf("GitOps mode requires GITHUB_TOKEN_FILE; development token is allowed only with development auth")
		}
	}
	if c.EventStoreMode != "postgres" && c.EventStoreMode != "memory" {
		return c, fmt.Errorf("EVENT_STORE_MODE must be explicitly set to postgres or memory")
	}
	if c.EventStoreMode == "postgres" && c.EventDatabaseURL == "" {
		return c, fmt.Errorf("EVENT_DATABASE_URL is required for PostgreSQL event storage")
	}
	if c.EventStoreMode == "memory" && c.AuthMode != "development" {
		return c, fmt.Errorf("EVENT_STORE_MODE=memory requires AUTH_MODE=development")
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
