package events

import (
	"context"
	"log/slog"
	"time"
)

type ChangeObserver struct {
	store    Store
	provider ChangeInspector
	logger   *slog.Logger
	interval time.Duration
	limit    int
}

func NewChangeObserver(store Store, provider ChangeInspector, logger *slog.Logger, interval time.Duration, limit int) *ChangeObserver {
	if interval <= 0 {
		interval = 30 * time.Second
	}
	if limit < 1 || limit > 100 {
		limit = 50
	}
	return &ChangeObserver{store: store, provider: provider, logger: logger, interval: interval, limit: limit}
}
func (o *ChangeObserver) Run(ctx context.Context) {
	ticker := time.NewTicker(o.interval)
	defer ticker.Stop()
	for {
		o.poll(ctx)
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
		}
	}
}
func (o *ChangeObserver) poll(ctx context.Context) {
	pending, err := o.store.ListUnresolvedChanges(ctx, o.limit)
	if err != nil {
		o.logger.Error("GitOps event observation query failed")
		return
	}
	for _, prior := range pending {
		state, inspectErr := o.provider.InspectChange(ctx, prior.GitOpsChangeReference)
		if inspectErr != nil {
			o.logger.Error("GitOps change inspection failed", "change", prior.GitOpsChangeReference)
			continue
		}
		typ := map[ChangeState]Type{ChangeAwaitingMerge: GitOpsChangeAwaitingMerge, ChangeMerged: GitOpsChangeMerged, ChangeRejected: GitOpsChangeRejected, ChangeFailed: GitOpsChangeFailed}[state]
		if typ == "" {
			continue
		}
		_, err = o.store.Append(ctx, Event{Category: GitOps, Type: typ, Source: "github-observer", Outcome: "observed", Subject: prior.Subject, Actor: Actor{Kind: "system", ID: "gitops-observer"}, OperationID: prior.OperationID, GitOpsChangeReference: prior.GitOpsChangeReference, DedupeKey: "gitops:" + prior.GitOpsChangeReference + ":" + string(typ)})
		if err != nil {
			o.logger.Error("GitOps transition persistence failed", "change", prior.GitOpsChangeReference)
		}
	}
}
