package config

import "testing"

func TestWriteModeFailsClosed(t *testing.T) {
	t.Setenv("TENANT_WRITE_MODE", "")
	t.Setenv("AUTH_MODE", "deny")
	if _, err := Load(); err == nil {
		t.Fatal("missing write mode accepted")
	}
	t.Setenv("TENANT_WRITE_MODE", "direct")
	if _, err := Load(); err == nil {
		t.Fatal("direct production mode accepted")
	}
}

func TestGitOpsRequiresRepositoryAndServerSideCredential(t *testing.T) {
	t.Setenv("TENANT_WRITE_MODE", "gitops")
	t.Setenv("AUTH_MODE", "deny")
	t.Setenv("GITOPS_REPOSITORY_OWNER", "owner")
	t.Setenv("GITOPS_REPOSITORY_NAME", "desired-state")
	t.Setenv("GITHUB_TOKEN_FILE", "/var/run/secrets/github/token")
	if _, err := Load(); err != nil {
		t.Fatal(err)
	}
}
