package events

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"
	"time"
)

const SchemaVersion = 1

type Category string

const (
	Audit     Category = "audit"
	GitOps    Category = "gitops"
	Lifecycle Category = "lifecycle"
)

type Type string

const (
	TenantCreateRequested     Type = "tenant.create.requested"
	TenantUpdateRequested     Type = "tenant.update.requested"
	TenantDeleteRequested     Type = "tenant.delete.requested"
	TenantDeleteApproved      Type = "tenant.delete.approved"
	TenantOperationAccepted   Type = "tenant.operation.accepted"
	TenantOperationFailed     Type = "tenant.operation.failed"
	GitOpsChangeRequested     Type = "gitops.change.requested"
	GitOpsChangeProposed      Type = "gitops.change.proposed"
	GitOpsChangeAwaitingMerge Type = "gitops.change.awaiting_merge"
	GitOpsChangeMerged        Type = "gitops.change.merged"
	GitOpsChangeRejected      Type = "gitops.change.rejected"
	GitOpsChangeFailed        Type = "gitops.change.failed"
	TenantObserved            Type = "tenant.observed"
	TenantPhaseChanged        Type = "tenant.phase.changed"
	TenantCapabilityChanged   Type = "tenant.capability.changed"
	TenantReady               Type = "tenant.ready"
	TenantDegraded            Type = "tenant.degraded"
	TenantTerminating         Type = "tenant.terminating"
	TenantDeleted             Type = "tenant.deleted"
)

type Actor struct{ Kind, ID string }
type Subject struct{ TenantName, TenantUID, Team, Environment string }
type Event struct {
	ID                                            string
	Sequence                                      int64
	SchemaVersion                                 int
	Category                                      Category
	Type                                          Type
	OccurredAt, RecordedAt                        time.Time
	Source, Outcome                               string
	Subject                                       Subject
	Actor                                         Actor
	RequestID, OperationID, GitOpsChangeReference string
	Details                                       map[string]string
	DedupeKey                                     string
}

var allowedTypes = map[Type]bool{
	TenantCreateRequested: true, TenantUpdateRequested: true, TenantDeleteRequested: true,
	TenantDeleteApproved: true, TenantOperationAccepted: true, TenantOperationFailed: true,
	GitOpsChangeRequested: true, GitOpsChangeProposed: true, GitOpsChangeAwaitingMerge: true,
	GitOpsChangeMerged: true, GitOpsChangeRejected: true, GitOpsChangeFailed: true,
	TenantObserved: true, TenantPhaseChanged: true, TenantCapabilityChanged: true,
	TenantReady: true, TenantDegraded: true, TenantTerminating: true, TenantDeleted: true,
}

var allowedDetails = map[string]bool{
	"oldResourceProfile": true, "newResourceProfile": true, "oldNetworkProfile": true,
	"newNetworkProfile": true, "oldAccessProfile": true, "newAccessProfile": true,
	"oldDeletionPolicy": true, "newDeletionPolicy": true, "deletionPolicy": true,
	"oldPhase": true, "newPhase": true, "capability": true, "oldStatus": true,
	"newStatus": true, "reason": true, "observedGeneration": true, "message": true,
}

func (e *Event) Normalize(now time.Time) error {
	if !allowedTypes[e.Type] {
		return fmt.Errorf("unsupported event type")
	}
	if e.SchemaVersion == 0 {
		e.SchemaVersion = SchemaVersion
	}
	if e.SchemaVersion != SchemaVersion {
		return fmt.Errorf("unsupported event schema version")
	}
	if e.OccurredAt.IsZero() {
		e.OccurredAt = now
	}
	if e.RecordedAt.IsZero() {
		e.RecordedAt = now
	}
	for key, value := range e.Details {
		if !allowedDetails[key] {
			return fmt.Errorf("event detail field %q is not allowed", key)
		}
		lower := strings.ToLower(key + "=" + value)
		for _, sensitive := range []string{"authorization", "password", "privatekey", "kubeconfig", "token", "secret"} {
			if strings.Contains(lower, sensitive) {
				return fmt.Errorf("event details contain sensitive material")
			}
		}
	}
	if e.DedupeKey == "" {
		return fmt.Errorf("event dedupe key is required")
	}
	if e.ID == "" {
		e.ID = "evt-" + Hash(e.DedupeKey)[:24]
	}
	return nil
}

func Hash(parts ...string) string {
	sum := sha256.Sum256([]byte(strings.Join(parts, "\x00")))
	return hex.EncodeToString(sum[:])
}
func MutationKey(operationID string, eventType Type) string {
	return "mutation:" + operationID + ":" + string(eventType)
}
func TransitionKey(uid string, generation int64, eventType Type, identity string) string {
	return fmt.Sprintf("tenant:%s:%d:%s:%s", uid, generation, eventType, Hash(identity)[:16])
}

type Filter struct {
	TenantName, Team, Environment string
	Category                      Category
	Type                          Type
	From, To                      time.Time
	BeforeSequence                int64
	Limit                         int
}
type Page struct {
	Items        []Event
	NextSequence int64
}
