package events

import (
	"context"
	"errors"
	"io"
	"log/slog"
	"testing"
	"time"
)

type fakeInspector struct {
	state ChangeState
	calls int
	err   error
}

func (f *fakeInspector) InspectChange(context.Context, string) (ChangeState, error) {
	f.calls++
	return f.state, f.err
}

type failingChangeStore struct {
	*MemoryStore
	failList bool
}

func (s *failingChangeStore) ListUnresolvedChanges(ctx context.Context, limit int) ([]Event, error) {
	if s.failList {
		return nil, errors.New("event store unavailable")
	}
	return s.MemoryStore.ListUnresolvedChanges(ctx, limit)
}
func TestChangeObserverPersistsTransitionsAndStopsTerminalPolling(t *testing.T) {
	store := NewMemoryStore()
	_, err := store.Append(context.Background(), Event{Category: GitOps, Type: GitOpsChangeProposed, Source: "platform-api", Outcome: "observed", Subject: Subject{TenantName: "payments-staging"}, GitOpsChangeReference: "pr-42", OperationID: "op", DedupeKey: "proposed"})
	if err != nil {
		t.Fatal(err)
	}
	provider := &fakeInspector{state: ChangeAwaitingMerge}
	observer := NewChangeObserver(store, provider, slog.New(slog.NewTextHandler(io.Discard, nil)), 0, 10)
	observer.poll(context.Background())
	provider.state = ChangeMerged
	observer.poll(context.Background())
	observer.poll(context.Background())
	if provider.calls != 2 {
		t.Fatalf("terminal change polled again: %d", provider.calls)
	}
	page, err := store.List(context.Background(), Filter{Category: GitOps, Limit: 10})
	if err != nil || len(page.Items) != 3 || page.Items[0].Type != GitOpsChangeMerged {
		t.Fatalf("events=%#v err=%v", page.Items, err)
	}
}

func TestChangeObserverRetriesDependenciesWithoutFabricatingTerminalState(t *testing.T) {
	store := &failingChangeStore{MemoryStore: NewMemoryStore()}
	_, _ = store.Append(context.Background(), Event{Category: GitOps, Type: GitOpsChangeProposed, Source: "platform-api", Outcome: "observed", Subject: Subject{TenantName: "payments-staging"}, GitOpsChangeReference: "pr-42", OperationID: "op", DedupeKey: "proposed"})
	provider := &fakeInspector{err: context.DeadlineExceeded}
	observer := NewChangeObserver(store, provider, slog.New(slog.NewTextHandler(io.Discard, nil)), time.Millisecond, 10)
	observer.poll(context.Background())
	page, _ := store.List(context.Background(), Filter{Category: GitOps, Limit: 10})
	if len(page.Items) != 1 {
		t.Fatalf("timeout fabricated transition: %#v", page.Items)
	}
	store.failList = true
	observer.poll(context.Background())
	if provider.calls != 1 {
		t.Fatalf("provider called while event store unavailable: %d", provider.calls)
	}
	store.failList = false
	provider.err = nil
	provider.state = ChangeAwaitingMerge
	observer.poll(context.Background())
	observer.poll(context.Background())
	page, _ = store.List(context.Background(), Filter{Category: GitOps, Limit: 10})
	if len(page.Items) != 2 {
		t.Fatalf("recovered transition was not deduped: %#v", page.Items)
	}
}
