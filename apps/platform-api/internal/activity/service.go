package activity

import (
	"context"
	"fmt"
	"time"

	"example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/authz"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/events"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/problem"
)

type Service struct {
	store      events.Store
	authorizer authz.Authorizer
}

func New(store events.Store, a authz.Authorizer) *Service {
	return &Service{store: store, authorizer: a}
}
func (s *Service) Health(ctx context.Context) error { return s.store.Health(ctx) }
func (s *Service) List(ctx context.Context, p authz.Principal, r api.ActivityRequest) (api.ActivityResponse, error) {
	if p.Role != "platform-admin" && r.Team == "" {
		if len(p.Teams) == 0 {
			return api.ActivityResponse{}, problem.New(403, "forbidden", "You are not authorized to read activity.")
		}
		r.Team = p.Teams[0]
	}
	if err := s.authorizer.Authorize(ctx, p, authz.ActivityRead, r.Team); err != nil {
		return api.ActivityResponse{}, err
	}
	if r.PageSize == 0 {
		r.PageSize = 25
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		return api.ActivityResponse{}, problem.Validation("pageSize must be between 1 and 100.")
	}
	fingerprint := events.Hash(r.TenantName, r.Team, r.Environment, r.Category, r.EventType, r.From.UTC().Format(time.RFC3339Nano), r.To.UTC().Format(time.RFC3339Nano), fmt.Sprint(r.PageSize))
	before, err := events.DecodeCursor(r.Cursor, fingerprint)
	if err != nil {
		return api.ActivityResponse{}, problem.New(400, "invalid_cursor", "The activity cursor is invalid for this query.")
	}
	page, err := s.store.List(ctx, events.Filter{TenantName: r.TenantName, Team: r.Team, Environment: r.Environment, Category: events.Category(r.Category), Type: events.Type(r.EventType), From: r.From, To: r.To, BeforeSequence: before, Limit: r.PageSize})
	if err != nil {
		return api.ActivityResponse{}, problem.New(503, "dependency_unavailable", "Durable activity history is unavailable.")
	}
	showAudit := p.Actions[authz.AuditRead]
	items := make([]api.ActivityRecord, 0, len(page.Items))
	for _, e := range page.Items {
		actor := "Platform system"
		actorID := ""
		if e.Actor.Kind == "human" {
			actor = "Platform user"
		}
		if showAudit {
			actorID = e.Actor.ID
			if actorID != "" {
				actor = actorID
			}
		}
		items = append(items, api.ActivityRecord{ID: e.ID, TenantID: e.Subject.TenantName, TenantName: e.Subject.TenantName, Category: string(e.Category), EventType: string(e.Type), Summary: summary(e.Type), Detail: detail(e), OccurredAt: e.OccurredAt, Actor: actor, ActorID: actorID, RequestID: visible(showAudit, e.RequestID), OperationID: visible(showAudit, e.OperationID), GitOpsChangeReference: e.GitOpsChangeReference, Source: e.Source})
	}
	return api.ActivityResponse{Items: items, NextCursor: events.EncodeCursor(page.NextSequence, fingerprint)}, nil
}
func visible(ok bool, value string) string {
	if ok {
		return value
	}
	return ""
}
func summary(t events.Type) string {
	m := map[events.Type]string{events.TenantCreateRequested: "Tenant requested", events.TenantUpdateRequested: "Tenant change requested", events.TenantDeleteRequested: "Tenant retirement requested", events.TenantDeleteApproved: "Destructive deletion approved", events.TenantOperationAccepted: "Operation accepted", events.GitOpsChangeProposed: "GitOps change proposed", events.GitOpsChangeMerged: "GitOps change merged", events.GitOpsChangeRejected: "GitOps change rejected", events.TenantObserved: "Tenant observed", events.TenantPhaseChanged: "Tenant phase changed", events.TenantCapabilityChanged: "Capability changed", events.TenantReady: "Tenant ready", events.TenantDegraded: "Tenant degraded", events.TenantTerminating: "Tenant terminating", events.TenantDeleted: "Tenant deleted"}
	if v := m[t]; v != "" {
		return v
	}
	return "Platform event"
}
func detail(e events.Event) string {
	d := e.Details
	if old, new := d["oldResourceProfile"], d["newResourceProfile"]; old != "" && new != "" {
		return "Resource profile changed from " + old + " to " + new + "."
	}
	if cap := d["capability"]; cap != "" {
		return fmt.Sprintf("%s changed from %s to %s (%s).", cap, d["oldStatus"], d["newStatus"], d["reason"])
	}
	if old, new := d["oldPhase"], d["newPhase"]; new != "" {
		return fmt.Sprintf("Tenant phase changed from %s to %s.", old, new)
	}
	return "A meaningful platform transition was recorded."
}
