package events

import (
	"context"
	"sort"
	"sync"
	"time"
)

type MemoryStore struct {
	mu          sync.Mutex
	events      []Event
	dedupe      map[string]int
	checkpoints map[string]Observation
	now         func() time.Time
	Failure     error
}

func NewMemoryStore() *MemoryStore {
	return &MemoryStore{dedupe: map[string]int{}, checkpoints: map[string]Observation{}, now: time.Now}
}
func (s *MemoryStore) Append(_ context.Context, e Event) (Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Failure != nil {
		return Event{}, s.Failure
	}
	if i, ok := s.dedupe[e.DedupeKey]; ok {
		return s.events[i], nil
	}
	if err := e.Normalize(s.now()); err != nil {
		return Event{}, err
	}
	e.Sequence = int64(len(s.events) + 1)
	s.dedupe[e.DedupeKey] = len(s.events)
	s.events = append(s.events, e)
	return e, nil
}
func (s *MemoryStore) List(_ context.Context, f Filter) (Page, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.Failure != nil {
		return Page{}, s.Failure
	}
	limit := f.Limit
	if limit < 1 {
		limit = 25
	}
	if limit > 100 {
		limit = 100
	}
	items := make([]Event, 0, limit)
	for i := len(s.events) - 1; i >= 0; i-- {
		e := s.events[i]
		if f.BeforeSequence > 0 && e.Sequence >= f.BeforeSequence {
			continue
		}
		if f.TenantName != "" && e.Subject.TenantName != f.TenantName {
			continue
		}
		if f.Team != "" && e.Subject.Team != f.Team {
			continue
		}
		if f.Environment != "" && e.Subject.Environment != f.Environment {
			continue
		}
		if f.Category != "" && e.Category != f.Category {
			continue
		}
		if f.Type != "" && e.Type != f.Type {
			continue
		}
		if !f.From.IsZero() && e.OccurredAt.Before(f.From) {
			continue
		}
		if !f.To.IsZero() && e.OccurredAt.After(f.To) {
			continue
		}
		items = append(items, e)
		if len(items) == limit+1 {
			break
		}
	}
	page := Page{Items: items}
	if len(items) > limit {
		page.Items = items[:limit]
		page.NextSequence = items[limit-1].Sequence
	}
	return page, nil
}
func (s *MemoryStore) ListUnresolvedChanges(_ context.Context, limit int) ([]Event, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	latest := map[string]Event{}
	for _, e := range s.events {
		if e.Category == GitOps && e.GitOpsChangeReference != "" {
			latest[e.GitOpsChangeReference] = e
		}
	}
	out := []Event{}
	for _, e := range latest {
		if e.Type == GitOpsChangeMerged || e.Type == GitOpsChangeRejected || e.Type == GitOpsChangeFailed {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool { return out[i].Sequence < out[j].Sequence })
	if limit > 0 && len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}
func (s *MemoryStore) RecordObservation(ctx context.Context, o Observation) ([]Event, error) {
	s.mu.Lock()
	previous, exists := s.checkpoints[o.Subject.TenantUID]
	s.mu.Unlock()
	events := observationEvents(previous, exists, o)
	out := make([]Event, 0, len(events))
	for _, e := range events {
		v, err := s.Append(ctx, e)
		if err != nil {
			return nil, err
		}
		out = append(out, v)
	}
	s.mu.Lock()
	s.checkpoints[o.Subject.TenantUID] = o
	s.mu.Unlock()
	return out, nil
}
func (s *MemoryStore) RecordDeletion(ctx context.Context, subject Subject, observedAt string) (Event, error) {
	e := Event{Category: Lifecycle, Type: TenantDeleted, Source: "tenant-observer", Outcome: "observed", Subject: subject, DedupeKey: "deleted:" + subject.TenantUID}
	if t, err := time.Parse(time.RFC3339Nano, observedAt); err == nil {
		e.OccurredAt = t
	}
	return s.Append(ctx, e)
}
func (s *MemoryStore) Health(context.Context) error { return s.Failure }
func (s *MemoryStore) Close()                       {}

func observationEvents(old Observation, exists bool, current Observation) []Event {
	at, _ := time.Parse(time.RFC3339Nano, current.ObservedAt)
	base := Event{Category: Lifecycle, Source: "tenant-observer", Outcome: "observed", Subject: current.Subject, OccurredAt: at}
	if !exists {
		e := base
		e.Type = TenantObserved
		e.Details = map[string]string{"newPhase": current.Phase, "observedGeneration": itoa(current.Generation)}
		e.DedupeKey = TransitionKey(current.Subject.TenantUID, current.Generation, e.Type, current.Phase)
		return []Event{e}
	}
	result := []Event{}
	if old.Phase != current.Phase {
		e := base
		e.Type = TenantPhaseChanged
		e.Details = map[string]string{"oldPhase": old.Phase, "newPhase": current.Phase, "observedGeneration": itoa(current.Generation)}
		e.DedupeKey = TransitionKey(current.Subject.TenantUID, current.Generation, e.Type, old.Phase+"->"+current.Phase)
		result = append(result, e)
		special := map[string]Type{"Ready": TenantReady, "Degraded": TenantDegraded, "Terminating": TenantTerminating}
		if typ := special[current.Phase]; typ != "" {
			x := base
			x.Type = typ
			x.DedupeKey = TransitionKey(current.Subject.TenantUID, current.Generation, typ, current.Phase)
			result = append(result, x)
		}
	}
	prior := map[string]Condition{}
	for _, c := range old.Conditions {
		prior[c.Type] = c
	}
	sort.Slice(current.Conditions, func(i, j int) bool { return current.Conditions[i].Type < current.Conditions[j].Type })
	for _, c := range current.Conditions {
		p, ok := prior[c.Type]
		if ok && p.Status == c.Status && p.Reason == c.Reason {
			continue
		}
		e := base
		e.Type = TenantCapabilityChanged
		e.Details = map[string]string{"capability": c.Type, "oldStatus": p.Status, "newStatus": c.Status, "reason": c.Reason, "observedGeneration": itoa(c.ObservedGeneration)}
		if c.Message != "" {
			e.Details["message"] = c.Message
		}
		e.DedupeKey = TransitionKey(current.Subject.TenantUID, current.Generation, e.Type, c.Type+":"+p.Status+":"+c.Status+":"+c.Reason)
		result = append(result, e)
	}
	return result
}
func itoa(v int64) string {
	if v == 0 {
		return "0"
	}
	var b [20]byte
	i := len(b)
	for v > 0 {
		i--
		b[i] = byte('0' + v%10)
		v /= 10
	}
	return string(b[i:])
}
