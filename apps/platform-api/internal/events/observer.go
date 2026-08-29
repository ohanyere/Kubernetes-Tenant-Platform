package events

import (
	"context"
	"log/slog"
	"time"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	toolscache "k8s.io/client-go/tools/cache"
)

type observationWork struct {
	tenant  *platformv1alpha1.Tenant
	deleted bool
}
type Observer struct {
	store      Store
	logger     *slog.Logger
	queue      chan observationWork
	retryDelay func(attempt int) time.Duration
}

func NewObserver(store Store, logger *slog.Logger, capacity int) *Observer {
	if capacity < 1 {
		capacity = 128
	}
	return &Observer{store: store, logger: logger, queue: make(chan observationWork, capacity), retryDelay: func(attempt int) time.Duration { return time.Duration(attempt) * 100 * time.Millisecond }}
}
func (o *Observer) Handler() toolscache.ResourceEventHandler {
	return toolscache.ResourceEventHandlerFuncs{AddFunc: func(obj any) { o.enqueue(obj, false) }, UpdateFunc: func(_, newObj any) { o.enqueue(newObj, false) }, DeleteFunc: func(obj any) {
		if tombstone, ok := obj.(toolscache.DeletedFinalStateUnknown); ok {
			obj = tombstone.Obj
		}
		o.enqueue(obj, true)
	}}
}
func (o *Observer) enqueue(obj any, deleted bool) {
	tenant, ok := obj.(*platformv1alpha1.Tenant)
	if !ok {
		return
	}
	select {
	case o.queue <- observationWork{tenant: tenant.DeepCopy(), deleted: deleted}:
	default:
		o.logger.Error("Tenant event observer queue is full", "tenant", tenant.Name)
	}
}
func (o *Observer) Run(ctx context.Context) {
	for {
		select {
		case <-ctx.Done():
			return
		case work := <-o.queue:
			err := o.persist(ctx, work)
			if err != nil {
				o.logger.Error("Tenant lifecycle event persistence failed", "tenant", work.tenant.Name, "event_result", "failed")
			}
		}
	}
}

func (o *Observer) persist(ctx context.Context, work observationWork) error {
	var err error
	for attempt := 1; attempt <= 3; attempt++ {
		if work.deleted {
			_, err = o.store.RecordDeletion(ctx, subject(work.tenant), time.Now().UTC().Format(time.RFC3339Nano))
		} else {
			_, err = o.store.RecordObservation(ctx, toObservation(work.tenant))
		}
		if err == nil {
			return nil
		}
		if attempt < 3 {
			timer := time.NewTimer(o.retryDelay(attempt))
			select {
			case <-ctx.Done():
				timer.Stop()
				return ctx.Err()
			case <-timer.C:
			}
		}
	}
	return err
}
func (o *Observer) Observe(ctx context.Context, t *platformv1alpha1.Tenant) ([]Event, error) {
	return o.store.RecordObservation(ctx, toObservation(t))
}
func toObservation(t *platformv1alpha1.Tenant) Observation {
	conditions := make([]Condition, 0, len(t.Status.Conditions))
	for _, c := range t.Status.Conditions {
		conditions = append(conditions, Condition{Type: c.Type, Status: string(c.Status), Reason: c.Reason, Message: c.Message, ObservedGeneration: c.ObservedGeneration, TransitionTime: c.LastTransitionTime.UTC().Format(time.RFC3339Nano)})
	}
	return Observation{Subject: subject(t), Generation: t.Generation, Phase: string(t.Status.Phase), Conditions: conditions, ObservedAt: metav1.Now().UTC().Format(time.RFC3339Nano)}
}
func subject(t *platformv1alpha1.Tenant) Subject {
	return Subject{TenantName: t.Name, TenantUID: string(t.UID), Team: t.Spec.Owner.Team, Environment: string(t.Spec.Environment)}
}
