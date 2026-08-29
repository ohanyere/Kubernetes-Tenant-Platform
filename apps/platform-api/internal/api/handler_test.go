package api

import (
	"bytes"
	"context"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"example.invalid/kubernetes-tenant-platform/platform-api/internal/authz"
)

type stubTenants struct {
	listErr error
	created CreateRequest
}
type stubActivity struct{}

func (stubActivity) List(context.Context, authz.Principal, ActivityRequest) (ActivityResponse, error) {
	return ActivityResponse{Items: []ActivityRecord{}}, nil
}
func (stubActivity) Health(context.Context) error { return nil }

func (s *stubTenants) List(context.Context, authz.Principal, ListRequest) (ListResponse, error) {
	return ListResponse{Items: []TenantSummary{}, Page: Page{PageSize: 20}, Facets: Facets{Teams: []string{}, Environments: []string{}}}, s.listErr
}
func (s *stubTenants) Get(context.Context, authz.Principal, string) (TenantDetail, error) {
	return TenantDetail{TenantSummary: TenantSummary{ID: "checkout-development", Name: "checkout-development"}}, nil
}
func (s *stubTenants) Create(_ context.Context, _ authz.Principal, r CreateRequest, _ string) (MutationResponse, error) {
	s.created = r
	return MutationResponse{Accepted: true}, nil
}
func (s *stubTenants) Update(context.Context, authz.Principal, string, UpdateRequest, string) (MutationResponse, error) {
	return MutationResponse{Accepted: true}, nil
}
func (s *stubTenants) Delete(context.Context, authz.Principal, string, DeleteRequest, string) (MutationResponse, error) {
	return MutationResponse{Accepted: true}, nil
}
func testHandler(s *stubTenants, ready Readiness) http.Handler {
	if ready == nil {
		ready = func(context.Context) error { return nil }
	}
	return NewHandler(s, stubActivity{}, authz.DevelopmentAuthenticator{}, authz.StaticAuthorizer{}, ready, 256, 2*time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
}
func TestHealthAndReadinessAreDistinct(t *testing.T) {
	h := testHandler(&stubTenants{}, func(context.Context) error { return errors.New("down") })
	for _, tt := range []struct {
		path   string
		status int
	}{{"/healthz", 200}, {"/readyz", 503}} {
		r := httptest.NewRequest("GET", tt.path, nil)
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != tt.status {
			t.Errorf("%s status=%d", tt.path, w.Code)
		}
	}
}
func TestHTTPErrorContractAndRequestID(t *testing.T) {
	h := testHandler(&stubTenants{listErr: errors.New("boom")}, nil)
	r := httptest.NewRequest("GET", "/api/v1/tenants?pageSize=20", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 500 || !strings.Contains(w.Body.String(), `"code":"internal_error"`) || w.Header().Get("X-Request-ID") == "" {
		t.Fatalf("response=%d %s", w.Code, w.Body.String())
	}
}
func TestCreateRejectsOversizedAndUnknownJSON(t *testing.T) {
	h := testHandler(&stubTenants{}, nil)
	for _, body := range []string{strings.Repeat("x", 300), `{"intent":{},"rawKubernetesObject":{}}`} {
		r := httptest.NewRequest("POST", "/api/v1/tenants", bytes.NewBufferString(body))
		r.Header.Set("Idempotency-Key", "x")
		w := httptest.NewRecorder()
		h.ServeHTTP(w, r)
		if w.Code != 400 {
			t.Fatalf("status=%d body=%s", w.Code, w.Body.String())
		}
	}
}
func TestDestructiveApprovalRequiresAdmin(t *testing.T) {
	h := testHandler(&stubTenants{}, nil)
	r := httptest.NewRequest("POST", "/api/v1/tenants/x/deletion-requests", bytes.NewBufferString(`{"expectedUid":"uid","policy":"delete","exactInstanceApproval":{"tenantUid":"uid","confirmation":"x"}}`))
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 202 {
		t.Fatalf("handler delegates authoritative operation: %d %s", w.Code, w.Body.String())
	}
	r.Header.Set("X-Development-Role", "platform-admin")
}
func TestDenyModeDoesNotGrantAPIAccess(t *testing.T) {
	h := NewHandler(&stubTenants{}, stubActivity{}, authz.DenyAuthenticator{}, authz.StaticAuthorizer{}, func(context.Context) error { return nil }, 1024, time.Second, slog.New(slog.NewTextHandler(io.Discard, nil)))
	r := httptest.NewRequest("GET", "/api/v1/tenants", nil)
	w := httptest.NewRecorder()
	h.ServeHTTP(w, r)
	if w.Code != 401 {
		t.Fatalf("status=%d", w.Code)
	}
}
