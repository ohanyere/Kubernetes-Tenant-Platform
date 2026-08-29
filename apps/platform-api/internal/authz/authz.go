package authz

import (
	"context"
	"net/http"
	"strings"

	"example.invalid/kubernetes-tenant-platform/platform-api/internal/problem"
)

type Action string

const (
	TenantList          Action = "tenant:list"
	TenantRead          Action = "tenant:read"
	TenantCreate        Action = "tenant:create"
	TenantUpdate        Action = "tenant:update"
	TenantDeleteRequest Action = "tenant:delete-request"
	TenantDeleteApprove Action = "tenant:delete-approve"
	ProfileRead         Action = "profile:read"
	HealthRead          Action = "platform-health:read"
	ActivityRead        Action = "activity:read"
	AuditRead           Action = "audit:read"
)

type Principal struct {
	ID          string          `json:"-"`
	DisplayName string          `json:"displayName"`
	Role        string          `json:"role"`
	Teams       []string        `json:"teams"`
	Actions     map[Action]bool `json:"-"`
}
type Authenticator interface {
	Authenticate(*http.Request) (Principal, error)
}
type Authorizer interface {
	Authorize(context.Context, Principal, Action, string) error
}

type DevelopmentAuthenticator struct{}

func (DevelopmentAuthenticator) Authenticate(r *http.Request) (Principal, error) {
	role := r.Header.Get("X-Development-Role")
	if role == "" {
		role = "developer"
	}
	id := r.Header.Get("X-Development-Principal")
	if id == "" {
		id = "developer@example.invalid"
	}
	teams := []string{"checkout"}
	if raw := r.Header.Get("X-Development-Teams"); raw != "" {
		teams = strings.Split(raw, ",")
	}
	a := map[Action]bool{TenantList: true, TenantRead: true, TenantCreate: true, TenantUpdate: true, TenantDeleteRequest: true, ProfileRead: true, ActivityRead: true}
	if role == "platform-admin" {
		a[TenantDeleteApprove] = true
		a[HealthRead] = true
		a[AuditRead] = true
	}
	return Principal{ID: id, DisplayName: id, Role: role, Teams: teams, Actions: a}, nil
}

type DenyAuthenticator struct{}

func (DenyAuthenticator) Authenticate(*http.Request) (Principal, error) {
	return Principal{}, problem.New(http.StatusUnauthorized, "authentication_required", "Production authentication is not configured.")
}

type StaticAuthorizer struct{}

func (StaticAuthorizer) Authorize(_ context.Context, p Principal, a Action, team string) error {
	if !p.Actions[a] {
		return problem.New(http.StatusForbidden, "forbidden", "You are not authorized to perform this operation.")
	}
	if team != "" && p.Role != "platform-admin" {
		for _, t := range p.Teams {
			if t == team {
				return nil
			}
		}
		return problem.New(http.StatusForbidden, "forbidden", "You are not authorized for this Tenant team.")
	}
	return nil
}
