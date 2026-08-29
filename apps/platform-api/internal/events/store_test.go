package events

import (
	"context"
	"testing"
	"time"
)

func TestMemoryStoreAppendDedupeAndFilteredKeysetPagination(t *testing.T) {
	s := NewMemoryStore()
	base := time.Date(2026, 8, 29, 12, 0, 0, 0, time.UTC)
	for i, team := range []string{"payments", "checkout", "payments"} {
		_, err := s.Append(context.Background(), Event{Category: Audit, Type: TenantCreateRequested, Source: "platform-api", Outcome: "requested", Subject: Subject{TenantName: team + "-development", Team: team, Environment: "development"}, OccurredAt: base.Add(time.Duration(i) * time.Minute), DedupeKey: "key-" + team + itoa(int64(i))})
		if err != nil {
			t.Fatal(err)
		}
	}
	duplicate, err := s.Append(context.Background(), Event{Category: Audit, Type: TenantCreateRequested, DedupeKey: "key-payments0"})
	if err != nil || duplicate.Sequence != 1 {
		t.Fatalf("dedupe=%#v err=%v", duplicate, err)
	}
	first, err := s.List(context.Background(), Filter{Team: "payments", Category: Audit, Limit: 1})
	if err != nil || len(first.Items) != 1 || first.Items[0].Sequence != 3 || first.NextSequence == 0 {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	second, err := s.List(context.Background(), Filter{Team: "payments", Category: Audit, BeforeSequence: first.NextSequence, Limit: 1})
	if err != nil || len(second.Items) != 1 || second.Items[0].Sequence != 1 || second.NextSequence != 0 {
		t.Fatalf("second=%#v err=%v", second, err)
	}
}

func TestEventSchemaAndSensitiveDetails(t *testing.T) {
	s := NewMemoryStore()
	if _, err := s.Append(context.Background(), Event{SchemaVersion: 2, Category: Audit, Type: TenantCreateRequested, DedupeKey: "bad-version"}); err == nil {
		t.Fatal("unsupported version accepted")
	}
	for key, value := range map[string]string{"token": "value", "message": "Authorization: bearer value", "reason": "privateKey exposed"} {
		if _, err := s.Append(context.Background(), Event{Category: Audit, Type: TenantCreateRequested, Details: map[string]string{key: value}, DedupeKey: "sensitive-" + key}); err == nil {
			t.Fatalf("sensitive detail accepted: %s", key)
		}
	}
}

func TestLifecycleObservationTransitionsAndReplay(t *testing.T) {
	s := NewMemoryStore()
	base := Observation{Subject: Subject{TenantName: "payments-production", TenantUID: "uid-a", Team: "payments", Environment: "production"}, Generation: 1, Phase: "Provisioning", ObservedAt: "2026-08-29T12:00:00Z", Conditions: []Condition{{Type: "CapacityReady", Status: "False", Reason: "Reconciling", ObservedGeneration: 1}}}
	first, err := s.RecordObservation(context.Background(), base)
	if err != nil || len(first) != 1 || first[0].Type != TenantObserved {
		t.Fatalf("first=%#v err=%v", first, err)
	}
	replay, err := s.RecordObservation(context.Background(), base)
	if err != nil || len(replay) != 0 {
		t.Fatalf("replay=%#v err=%v", replay, err)
	}
	ready := base
	ready.Generation = 2
	ready.Phase = "Ready"
	ready.ObservedAt = "2026-08-29T12:05:00Z"
	ready.Conditions = []Condition{{Type: "CapacityReady", Status: "True", Reason: "Reconciled", ObservedGeneration: 2}}
	changed, err := s.RecordObservation(context.Background(), ready)
	if err != nil || !hasType(changed, TenantPhaseChanged) || !hasType(changed, TenantCapabilityChanged) || !hasType(changed, TenantReady) {
		t.Fatalf("changed=%#v err=%v", changed, err)
	}
	degraded := ready
	degraded.Generation = 3
	degraded.Phase = "Degraded"
	degraded.Conditions = []Condition{{Type: "CapacityReady", Status: "False", Reason: "OwnershipConflict", ObservedGeneration: 3}}
	changed, err = s.RecordObservation(context.Background(), degraded)
	if err != nil || !hasType(changed, TenantDegraded) {
		t.Fatalf("degraded=%#v err=%v", changed, err)
	}
	if _, err = s.RecordDeletion(context.Background(), degraded.Subject, "2026-08-29T12:10:00Z"); err != nil {
		t.Fatal(err)
	}
	newUID := base
	newUID.Subject.TenantUID = "uid-b"
	observed, err := s.RecordObservation(context.Background(), newUID)
	if err != nil || len(observed) != 1 || observed[0].Type != TenantObserved {
		t.Fatalf("recreation=%#v err=%v", observed, err)
	}
}

func hasType(events []Event, typ Type) bool {
	for _, event := range events {
		if event.Type == typ {
			return true
		}
	}
	return false
}
