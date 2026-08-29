package github

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

type roundTripFunc func(*http.Request) (*http.Response, error)

func (f roundTripFunc) RoundTrip(r *http.Request) (*http.Response, error) { return f(r) }

type failingTokenSource struct{ err error }

func (s failingTokenSource) Token(context.Context) (string, error) { return "", s.err }

func TestProviderUsesAuthenticatedGitHubContract(t *testing.T) {
	calls := []string{}
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer test-token" || r.Header.Get("X-GitHub-Api-Version") != "2022-11-28" {
			t.Errorf("authentication headers missing")
		}
		calls = append(calls, r.Method+" "+r.URL.Path)
		w.Header().Set("Content-Type", "application/json")
		switch {
		case strings.Contains(r.URL.Path, "/git/ref/heads/"):
			json.NewEncoder(w).Encode(map[string]any{"object": map[string]string{"sha": "base"}})
		case r.Method == "GET" && strings.Contains(r.URL.Path, "/contents/"):
			w.WriteHeader(404)
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/git/refs"):
			w.WriteHeader(201)
		case r.Method == "PUT":
			json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "commit"}})
		case r.Method == "GET" && strings.HasSuffix(r.URL.Path, "/pulls"):
			json.NewEncoder(w).Encode([]any{})
		case r.Method == "POST" && strings.HasSuffix(r.URL.Path, "/pulls"):
			json.NewEncoder(w).Encode(map[string]any{"number": 7, "state": "open", "html_url": "https://example.invalid/pr/7", "head": map[string]string{"sha": "commit"}})
		}
	}))
	defer server.Close()
	p := New(server.URL, "owner", "repo", server.Client(), StaticDevelopmentToken("test-token"))
	ctx := context.Background()
	if sha, err := p.DefaultBranchHead(ctx, "trunk"); err != nil || sha != "base" {
		t.Fatal(sha, err)
	}
	if f, err := p.GetFile(ctx, "tenants/x.yaml", "trunk"); err != nil || f.Exists {
		t.Fatal(f, err)
	}
	if err := p.CreateBranch(ctx, "tenant/create/x/digest", "base"); err != nil {
		t.Fatal(err)
	}
	if sha, err := p.PutFile(ctx, "tenants/x.yaml", "branch", []byte("kind: Tenant\n"), "", "create"); err != nil || sha != "commit" {
		t.Fatal(sha, err)
	}
	pr, err := p.CreatePullRequest(ctx, "branch", "trunk", "title", "body")
	if err != nil || pr.ID != 7 {
		t.Fatal(pr, err)
	}
	if len(calls) != 5 {
		t.Fatalf("calls=%v", calls)
	}
}
func TestProviderMapsRateLimitWithoutLeakingPayload(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.WriteHeader(429)
		w.Write([]byte(`{"secret":"must-not-leak"}`))
	}))
	defer server.Close()
	p := New(server.URL, "owner", "repo", server.Client(), StaticDevelopmentToken("token"))
	_, err := p.DefaultBranchHead(context.Background(), "main")
	if err == nil || strings.Contains(err.Error(), "must-not-leak") {
		t.Fatalf("unsafe error: %v", err)
	}
}

func TestProviderMapsNetworkFailuresAndSecretsToStableSafeErrors(t *testing.T) {
	for _, transportErr := range []error{errors.New("connection refused: token=secret"), context.DeadlineExceeded} {
		p := New("https://example.invalid", "owner", "repo", &http.Client{Transport: roundTripFunc(func(*http.Request) (*http.Response, error) { return nil, transportErr })}, StaticDevelopmentToken("super-secret-token"))
		_, err := p.DefaultBranchHead(context.Background(), "main")
		if err == nil || err.Error() != "GitHub is unavailable." || strings.Contains(err.Error(), "secret") {
			t.Fatalf("unsafe or unstable transport error: %v", err)
		}
	}
	p := New("https://example.invalid", "owner", "repo", http.DefaultClient, failingTokenSource{err: errors.New("private-key-material")})
	_, err := p.DefaultBranchHead(context.Background(), "main")
	if err == nil || err.Error() != "GitHub authentication is unavailable." || strings.Contains(err.Error(), "private-key-material") {
		t.Fatalf("authentication detail leaked: %v", err)
	}
}

func TestProviderReadsMergedPullRequestAndDeletesBySHA(t *testing.T) {
	var deleted map[string]string
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "application/json")
		if r.Method == http.MethodGet {
			json.NewEncoder(w).Encode([]any{map[string]any{"number": 9, "state": "closed", "merged_at": "2026-08-29T00:00:00Z", "html_url": "https://example.invalid/pr/9", "head": map[string]string{"sha": "merged-sha"}}})
			return
		}
		if err := json.NewDecoder(r.Body).Decode(&deleted); err != nil {
			t.Error(err)
		}
		json.NewEncoder(w).Encode(map[string]any{"commit": map[string]string{"sha": "delete-sha"}})
	}))
	defer server.Close()
	p := New(server.URL, "owner", "repo", server.Client(), StaticDevelopmentToken("token"))
	pr, err := p.FindPullRequest(context.Background(), "tenant/delete/payments/digest")
	if err != nil || pr == nil || !pr.Merged || pr.State != "closed" || pr.HeadSHA != "merged-sha" {
		t.Fatalf("pr=%#v err=%v", pr, err)
	}
	sha, err := p.DeleteFile(context.Background(), "tenants/x.yaml", "branch", "file-sha", "delete")
	if err != nil || sha != "delete-sha" || deleted["sha"] != "file-sha" || deleted["branch"] != "branch" {
		t.Fatalf("sha=%s payload=%#v err=%v", sha, deleted, err)
	}
}

func TestProviderInspectsChangeState(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		json.NewEncoder(w).Encode(map[string]any{"state": "closed", "merged": true})
	}))
	defer server.Close()
	p := New(server.URL, "owner", "repo", server.Client(), StaticDevelopmentToken("token"))
	state, err := p.InspectChange(context.Background(), "pr-17")
	if err != nil || state != "merged" {
		t.Fatalf("state=%s err=%v", state, err)
	}
	if _, err = p.InspectChange(context.Background(), "branch-17"); err == nil {
		t.Fatal("invalid change reference accepted")
	}
}
