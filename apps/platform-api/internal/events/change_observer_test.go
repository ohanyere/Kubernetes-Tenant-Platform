package events

import (
	"context"
	"io"
	"log/slog"
	"testing"
)

type fakeInspector struct {
	state ChangeState
	calls int
}

func (f *fakeInspector) InspectChange(context.Context, string) (ChangeState, error) {
	f.calls++
	return f.state, nil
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
