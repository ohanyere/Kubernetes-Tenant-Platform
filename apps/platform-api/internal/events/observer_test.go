package events

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
)

type recoveringObservationStore struct {
	*MemoryStore
	calls int
}

func (s *recoveringObservationStore) RecordObservation(ctx context.Context, observation Observation) ([]Event, error) {
	s.calls++
	if s.calls < 3 {
		return nil, errors.New("event store unavailable")
	}
	return s.MemoryStore.RecordObservation(ctx, observation)
}

func TestObserverUsesUIDAndMeaningfulTenantState(t *testing.T) {
	store := NewMemoryStore()
	observer := NewObserver(store, slog.New(slog.NewTextHandler(io.Discard, nil)), 4)
	tenant := &platformv1alpha1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: "payments-production", UID: types.UID("uid-a"), Generation: 1}, Spec: platformv1alpha1.TenantSpec{Owner: platformv1alpha1.TenantOwner{Team: "payments"}, Environment: platformv1alpha1.TenantEnvironmentProduction}, Status: platformv1alpha1.TenantStatus{Phase: platformv1alpha1.TenantPhaseProvisioning, Conditions: []metav1.Condition{{Type: "NetworkReady", Status: metav1.ConditionFalse, Reason: "Reconciling"}}}}
	first, err := observer.Observe(context.Background(), tenant)
	if err != nil || len(first) != 1 || first[0].Type != TenantObserved {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	tenant.Status.Conditions[0].Reason = "OwnershipConflict"
	changed, err := observer.Observe(context.Background(), tenant)
	if err != nil || len(changed) != 1 || changed[0].Details["reason"] != "OwnershipConflict" {
		t.Fatalf("conflict=%#v err=%v", changed, err)
	}
	replay, err := observer.Observe(context.Background(), tenant)
	if err != nil || len(replay) != 0 {
		t.Fatalf("replay=%#v err=%v", replay, err)
	}
}

func TestObserverRetriesOutageWithBoundedBackoffAndDedupe(t *testing.T) {
	store := &recoveringObservationStore{MemoryStore: NewMemoryStore()}
	observer := NewObserver(store, slog.New(slog.NewTextHandler(io.Discard, nil)), 1)
	observer.retryDelay = func(int) time.Duration { return 0 }
	tenant := &platformv1alpha1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: "payments-production", UID: types.UID("uid-a"), Generation: 1}, Spec: platformv1alpha1.TenantSpec{Owner: platformv1alpha1.TenantOwner{Team: "payments"}, Environment: platformv1alpha1.TenantEnvironmentProduction}}
	if err := observer.persist(context.Background(), observationWork{tenant: tenant}); err != nil || store.calls != 3 {
		t.Fatalf("calls=%d err=%v", store.calls, err)
	}
	if events, err := observer.Observe(context.Background(), tenant); err != nil || len(events) != 0 {
		t.Fatalf("replay was not deduped: %#v %v", events, err)
	}
}
