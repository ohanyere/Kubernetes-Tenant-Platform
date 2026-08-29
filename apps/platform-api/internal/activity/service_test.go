package activity

import (
	"context"
	"testing"
	"time"

	"example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/authz"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/events"
)

func TestActivityAuthorizationActorVisibilityAndCursorBinding(t *testing.T) {
	store := events.NewMemoryStore()
	for i := 0; i < 3; i++ {
		_, err := store.Append(context.Background(), events.Event{Category: events.Audit, Type: events.TenantCreateRequested, Source: "platform-api", Outcome: "requested", Subject: events.Subject{TenantName: "payments-production", Team: "payments", Environment: "production"}, Actor: events.Actor{Kind: "human", ID: "principal-123"}, OccurredAt: time.Now().Add(time.Duration(i) * time.Minute), DedupeKey: "activity-" + string(rune('a'+i))})
		if err != nil {
			t.Fatal(err)
		}
	}
	service := New(store, authz.StaticAuthorizer{})
	developer := authz.Principal{ID: "developer", Teams: []string{"payments"}, Actions: map[authz.Action]bool{authz.ActivityRead: true}}
	first, err := service.List(context.Background(), developer, api.ActivityRequest{Team: "payments", PageSize: 2})
	if err != nil || len(first.Items) != 2 || first.NextCursor == "" {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	if first.Items[0].ActorID != "" || first.Items[0].Actor != "Platform user" {
		t.Fatalf("actor leaked: %#v", first.Items[0])
	}
	if _, err = service.List(context.Background(), developer, api.ActivityRequest{Team: "checkout", PageSize: 2, Cursor: first.NextCursor}); err == nil {
		t.Fatal("cross-team or mismatched cursor accepted")
	}
	admin := developer
	admin.Role = "platform-admin"
	admin.Actions[authz.AuditRead] = true
	visible, err := service.List(context.Background(), admin, api.ActivityRequest{Team: "payments", PageSize: 2})
	if err != nil || visible.Items[0].ActorID != "principal-123" {
		t.Fatalf("audit visibility=%#v err=%v", visible, err)
	}
}

func TestActivityBoundsAndUnavailable(t *testing.T) {
	store := events.NewMemoryStore()
	service := New(store, authz.StaticAuthorizer{})
	p := authz.Principal{Teams: []string{"payments"}, Actions: map[authz.Action]bool{authz.ActivityRead: true}}
	if _, err := service.List(context.Background(), p, api.ActivityRequest{Team: "payments", PageSize: 101}); err == nil {
		t.Fatal("unbounded activity accepted")
	}
	store.Failure = context.DeadlineExceeded
	if _, err := service.List(context.Background(), p, api.ActivityRequest{Team: "payments", PageSize: 25}); err == nil {
		t.Fatal("store failure hidden")
	}
}
