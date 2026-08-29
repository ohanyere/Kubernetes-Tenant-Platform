package authz

import (
	"context"
	"net/http/httptest"
	"testing"
)

func TestDevelopmentRolesAndTeamBoundary(t *testing.T) {
	r := httptest.NewRequest("GET", "/", nil)
	p, err := (DevelopmentAuthenticator{}).Authenticate(r)
	if err != nil || p.Actions[TenantDeleteApprove] {
		t.Fatalf("developer unexpectedly approves: %v", err)
	}
	z := StaticAuthorizer{}
	if err = z.Authorize(context.Background(), p, TenantRead, "checkout"); err != nil {
		t.Fatal(err)
	}
	if err = z.Authorize(context.Background(), p, TenantRead, "payments"); err == nil {
		t.Fatal("cross-team access allowed")
	}
	r.Header.Set("X-Development-Role", "platform-admin")
	p, _ = (DevelopmentAuthenticator{}).Authenticate(r)
	if !p.Actions[TenantDeleteApprove] {
		t.Fatal("admin lacks approval action")
	}
}
func TestDenyAuthenticator(t *testing.T) {
	if _, err := (DenyAuthenticator{}).Authenticate(httptest.NewRequest("GET", "/", nil)); err == nil {
		t.Fatal("default authenticator granted access")
	}
}
