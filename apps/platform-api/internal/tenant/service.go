package tenant

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"sort"
	"strings"
	"time"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/authz"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/desiredstate"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/events"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/pagination"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/problem"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
)

const approvalAnnotation = "platform.example.io/deletion-approved-uid"
const idempotencyAnnotation = "platform.example.io/create-idempotency-hash"

type Service struct {
	client     client.Client
	apiReader  client.Reader
	authorizer authz.Authorizer
	now        func() time.Time
	writer     desiredstate.Writer
	events     events.Store
}

func (s *Service) WithWriter(w desiredstate.Writer) *Service  { s.writer = w; return s }
func (s *Service) WithEventStore(store events.Store) *Service { s.events = store; return s }

func New(c client.Client, a authz.Authorizer, readers ...client.Reader) *Service {
	reader := client.Reader(c)
	if len(readers) > 0 {
		reader = readers[0]
	}
	return &Service{client: c, apiReader: reader, authorizer: a, now: time.Now}
}

func (s *Service) List(ctx context.Context, p authz.Principal, r api.ListRequest) (api.ListResponse, error) {
	if err := s.authorizer.Authorize(ctx, p, authz.TenantList, ""); err != nil {
		return api.ListResponse{}, err
	}
	if r.PageSize < 1 || r.PageSize > 100 {
		return api.ListResponse{}, problem.Validation("pageSize must be between 1 and 100.")
	}
	fp := fmt.Sprintf("%s|%s|%s|%v|%v|%v|%v|%s|%s", r.Search, r.Team, r.Environment, r.Phases, r.ResourceProfiles, r.NetworkProfiles, r.AccessProfiles, r.SortField, r.SortDirection)
	offset, err := pagination.Decode(r.Cursor, fp)
	if err != nil {
		return api.ListResponse{}, err
	}
	var list platformv1alpha1.TenantList
	if err = s.client.List(ctx, &list); err != nil {
		return api.ListResponse{}, err
	}
	items := make([]api.TenantSummary, 0, len(list.Items))
	teams := map[string]bool{}
	envs := map[string]bool{}
	for i := range list.Items {
		t := &list.Items[i]
		teams[t.Spec.Owner.Team] = true
		envs[string(t.Spec.Environment)] = true
		v := summary(t)
		if matches(v, r) {
			items = append(items, v)
		}
	}
	sort.SliceStable(items, func(i, j int) bool {
		less := sortValue(items[i], r.SortField) < sortValue(items[j], r.SortField)
		if r.SortDirection == "desc" {
			return !less
		}
		return less
	})
	total := len(items)
	if offset > total {
		return api.ListResponse{}, problem.Validation("The pagination cursor is past the end of this result set.")
	}
	end := offset + r.PageSize
	if end > total {
		end = total
	}
	page := api.Page{Total: total, PageSize: r.PageSize}
	if end < total {
		page.NextCursor = pagination.Encode(end, fp)
	}
	if offset > 0 {
		prev := offset - r.PageSize
		if prev < 0 {
			prev = 0
		}
		page.PreviousCursor = pagination.Encode(prev, fp)
	}
	return api.ListResponse{Items: items[offset:end], Page: page, Facets: api.Facets{Teams: keys(teams), Environments: keys(envs)}}, nil
}
func matches(t api.TenantSummary, r api.ListRequest) bool {
	needle := strings.ToLower(strings.TrimSpace(r.Search))
	return (needle == "" || strings.Contains(strings.ToLower(t.Name+" "+t.Team+" "+t.Environment), needle)) && (r.Team == "" || t.Team == r.Team) && (r.Environment == "" || t.Environment == r.Environment) && containsOrEmpty(r.Phases, t.Phase) && containsOrEmpty(r.ResourceProfiles, t.ResourceProfile) && containsOrEmpty(r.NetworkProfiles, t.NetworkProfile) && containsOrEmpty(r.AccessProfiles, t.AccessProfile)
}
func containsOrEmpty(a []string, v string) bool {
	if len(a) == 0 {
		return true
	}
	for _, x := range a {
		if x == v {
			return true
		}
	}
	return false
}
func sortValue(t api.TenantSummary, f string) string {
	switch f {
	case "team":
		return t.Team + "\x00" + t.Name
	case "environment":
		return t.Environment + "\x00" + t.Name
	case "phase":
		return t.Phase + "\x00" + t.Name
	case "updatedAt":
		return t.UpdatedAt.UTC().Format(time.RFC3339Nano) + "\x00" + t.Name
	default:
		return t.Name
	}
}
func keys(m map[string]bool) []string {
	r := make([]string, 0, len(m))
	for k := range m {
		r = append(r, k)
	}
	sort.Strings(r)
	return r
}

func (s *Service) Get(ctx context.Context, p authz.Principal, name string) (api.TenantDetail, error) {
	var t platformv1alpha1.Tenant
	if err := s.client.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
		return api.TenantDetail{}, err
	}
	if err := s.authorizer.Authorize(ctx, p, authz.TenantRead, t.Spec.Owner.Team); err != nil {
		return api.TenantDetail{}, err
	}
	return detail(&t), nil
}
func (s *Service) Create(ctx context.Context, p authz.Principal, r api.CreateRequest, key string) (api.MutationResponse, error) {
	if err := s.authorizer.Authorize(ctx, p, authz.TenantCreate, r.Intent.Team); err != nil {
		return api.MutationResponse{}, err
	}
	if err := validateIntent(r.Intent); err != nil {
		return api.MutationResponse{}, err
	}
	if key == "" || len(key) > 128 {
		return api.MutationResponse{}, problem.Validation("A valid Idempotency-Key header is required.")
	}
	name := r.Intent.Team + "-" + r.Intent.Environment
	operationID := events.Hash(key, "create", name)
	if err := s.audit(ctx, p, events.TenantCreateRequested, operationID, events.Subject{TenantName: name, Team: r.Intent.Team, Environment: r.Intent.Environment}, map[string]string{"newResourceProfile": r.Intent.ResourceProfile, "newNetworkProfile": r.Intent.NetworkProfile, "newAccessProfile": r.Intent.AccessProfile, "newDeletionPolicy": r.Intent.DeletionPolicy}); err != nil {
		return api.MutationResponse{}, err
	}
	if s.writer != nil {
		digest := desiredstate.Digest(key, desiredstate.Create, name, &r.Intent)
		change, err := s.writer.Propose(ctx, desiredstate.Request{Operation: desiredstate.Create, TenantName: name, Intent: &r.Intent, IdempotencyDigest: digest})
		if err != nil {
			s.outcome(ctx, p, operationID, events.Subject{TenantName: name, Team: r.Intent.Team, Environment: r.Intent.Environment}, events.TenantOperationFailed, "failed", "")
			return api.MutationResponse{}, err
		}
		if err = s.outcome(ctx, p, operationID, events.Subject{TenantName: name, Team: r.Intent.Team, Environment: r.Intent.Environment}, events.TenantOperationAccepted, "accepted", change.ID); err != nil {
			return api.MutationResponse{}, err
		}
		return api.MutationResponse{Accepted: true, Change: change}, nil
	}
	hashBytes := sha256.Sum256([]byte(key + "\x00" + fmt.Sprintf("%v", r.Intent)))
	hash := hex.EncodeToString(hashBytes[:])
	t := platformv1alpha1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: map[string]string{idempotencyAnnotation: hash}}, Spec: platformv1alpha1.TenantSpec{Owner: platformv1alpha1.TenantOwner{Team: r.Intent.Team}, Environment: platformv1alpha1.TenantEnvironment(r.Intent.Environment), ResourceProfile: platformv1alpha1.ResourceProfile(r.Intent.ResourceProfile), NetworkProfile: platformv1alpha1.NetworkProfile(r.Intent.NetworkProfile), AccessProfile: platformv1alpha1.AccessProfile(r.Intent.AccessProfile), DeletionPolicy: platformv1alpha1.TenantDeletionPolicy(r.Intent.DeletionPolicy)}}
	if err := s.client.Create(ctx, &t); err != nil {
		if apierrors.IsAlreadyExists(err) {
			var existing platformv1alpha1.Tenant
			if getErr := s.apiReader.Get(ctx, client.ObjectKey{Name: name}, &existing); getErr == nil && existing.Annotations[idempotencyAnnotation] == hash {
				d := detail(&existing)
				if outcomeErr := s.outcome(ctx, p, operationID, events.Subject{TenantName: name, TenantUID: string(existing.UID), Team: r.Intent.Team, Environment: r.Intent.Environment}, events.TenantOperationAccepted, "accepted", ""); outcomeErr != nil {
					return api.MutationResponse{}, outcomeErr
				}
				return directResponse("create", name, "Tenant exists and matches the idempotent request.", &d, s.now()), nil
			}
		}
		return api.MutationResponse{}, err
	}
	if err := s.outcome(ctx, p, operationID, events.Subject{TenantName: name, TenantUID: string(t.UID), Team: r.Intent.Team, Environment: r.Intent.Environment}, events.TenantOperationAccepted, "accepted", ""); err != nil {
		return api.MutationResponse{}, err
	}
	d := detail(&t)
	return directResponse("create", name, "Tenant was written directly for development.", &d, s.now()), nil
}
func (s *Service) Update(ctx context.Context, p authz.Principal, name string, r api.UpdateRequest, key string) (api.MutationResponse, error) {
	var t platformv1alpha1.Tenant
	if err := s.client.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
		return api.MutationResponse{}, err
	}
	if err := s.authorizer.Authorize(ctx, p, authz.TenantUpdate, t.Spec.Owner.Team); err != nil {
		return api.MutationResponse{}, err
	}
	if t.Generation != r.ExpectedGeneration {
		return api.MutationResponse{}, problem.New(409, "conflict", "The Tenant changed; refresh it before trying again.")
	}
	oldIntent := intent(&t)
	if r.Changes.ResourceProfile != nil {
		t.Spec.ResourceProfile = platformv1alpha1.ResourceProfile(*r.Changes.ResourceProfile)
	}
	if r.Changes.NetworkProfile != nil {
		t.Spec.NetworkProfile = platformv1alpha1.NetworkProfile(*r.Changes.NetworkProfile)
	}
	if r.Changes.AccessProfile != nil {
		t.Spec.AccessProfile = platformv1alpha1.AccessProfile(*r.Changes.AccessProfile)
	}
	if r.Changes.DeletionPolicy != nil {
		t.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicy(*r.Changes.DeletionPolicy)
	}
	if err := validateIntent(intent(&t)); err != nil {
		return api.MutationResponse{}, err
	}
	if key == "" || len(key) > 128 {
		return api.MutationResponse{}, problem.Validation("A valid Idempotency-Key header is required.")
	}
	operationID := events.Hash(key, "update", name)
	details := changeDetails(oldIntent, intent(&t))
	subject := events.Subject{TenantName: name, TenantUID: string(t.UID), Team: t.Spec.Owner.Team, Environment: string(t.Spec.Environment)}
	if err := s.audit(ctx, p, events.TenantUpdateRequested, operationID, subject, details); err != nil {
		return api.MutationResponse{}, err
	}
	if s.writer != nil {
		i := intent(&t)
		digest := desiredstate.Digest(key, desiredstate.Update, name, &i)
		change, err := s.writer.Propose(ctx, desiredstate.Request{Operation: desiredstate.Update, TenantName: name, Intent: &i, IdempotencyDigest: digest, ExpectedRevision: r.ExpectedDesiredRevision})
		if err != nil {
			return api.MutationResponse{}, err
		}
		if err = s.outcome(ctx, p, operationID, subject, events.TenantOperationAccepted, "accepted", change.ID); err != nil {
			return api.MutationResponse{}, err
		}
		return api.MutationResponse{Accepted: true, Change: change}, nil
	}
	if err := s.client.Update(ctx, &t); err != nil {
		return api.MutationResponse{}, err
	}
	if err := s.outcome(ctx, p, operationID, subject, events.TenantOperationAccepted, "accepted", ""); err != nil {
		return api.MutationResponse{}, err
	}
	d := detail(&t)
	return directResponse("update", name, "Tenant was updated directly for development.", &d, s.now()), nil
}
func (s *Service) Delete(ctx context.Context, p authz.Principal, name string, r api.DeleteRequest, key string) (api.MutationResponse, error) {
	var t platformv1alpha1.Tenant
	if err := s.client.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
		return api.MutationResponse{}, err
	}
	if err := s.authorizer.Authorize(ctx, p, authz.TenantDeleteRequest, t.Spec.Owner.Team); err != nil {
		return api.MutationResponse{}, err
	}
	if string(t.UID) != r.ExpectedUID || r.ExpectedUID == "" {
		return api.MutationResponse{}, problem.New(409, "conflict", "The Tenant instance changed; refresh it before deletion.")
	}
	if r.Policy != "retain" && r.Policy != "delete" {
		return api.MutationResponse{}, problem.Validation("The deletion policy is invalid.")
	}
	if key == "" || len(key) > 128 {
		return api.MutationResponse{}, problem.Validation("A valid Idempotency-Key header is required.")
	}
	operationID := events.Hash(key, "delete", name)
	subject := events.Subject{TenantName: name, TenantUID: string(t.UID), Team: t.Spec.Owner.Team, Environment: string(t.Spec.Environment)}
	if err := s.audit(ctx, p, events.TenantDeleteRequested, operationID, subject, map[string]string{"deletionPolicy": r.Policy}); err != nil {
		return api.MutationResponse{}, err
	}
	if s.writer != nil {
		result, err := s.deleteGitOps(ctx, p, &t, r, key, operationID, subject)
		if err != nil {
			return api.MutationResponse{}, err
		}
		if err = s.outcome(ctx, p, operationID, subject, events.TenantOperationAccepted, "accepted", result.Change.ID); err != nil {
			return api.MutationResponse{}, err
		}
		return result, nil
	}
	if r.Policy != string(t.Spec.DeletionPolicy) {
		t.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicy(r.Policy)
		if err := s.client.Update(ctx, &t); err != nil {
			return api.MutationResponse{}, err
		}
	}
	if r.Policy == "delete" {
		if err := s.authorizer.Authorize(ctx, p, authz.TenantDeleteApprove, t.Spec.Owner.Team); err != nil {
			return api.MutationResponse{}, err
		}
		if r.ExactInstanceApproval == nil || r.ExactInstanceApproval.TenantUID != string(t.UID) || r.ExactInstanceApproval.Confirmation != t.Name {
			return api.MutationResponse{}, problem.New(409, "deletion_approval_required", "Approval must match the exact Tenant UID and name.")
		}
		if err := s.audit(ctx, p, events.TenantDeleteApproved, operationID, subject, map[string]string{"deletionPolicy": "delete"}); err != nil {
			return api.MutationResponse{}, err
		}
		base := t.DeepCopy()
		if t.Annotations == nil {
			t.Annotations = map[string]string{}
		}
		t.Annotations[approvalAnnotation] = string(t.UID)
		if err := s.client.Patch(ctx, &t, client.MergeFrom(base)); err != nil {
			return api.MutationResponse{}, err
		}
		if err := s.apiReader.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
			return api.MutationResponse{}, err
		}
		if string(t.UID) != r.ExpectedUID || t.Annotations[approvalAnnotation] != string(t.UID) {
			return api.MutationResponse{}, problem.New(409, "conflict", "The Tenant changed while deletion was approved.")
		}
	}
	uid := types.UID(r.ExpectedUID)
	if err := s.client.Delete(ctx, &t, &client.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid}}); err != nil {
		return api.MutationResponse{}, err
	}
	if err := s.outcome(ctx, p, operationID, subject, events.TenantOperationAccepted, "accepted", ""); err != nil {
		return api.MutationResponse{}, err
	}
	msg := "Tenant removal accepted; managed infrastructure will remain."
	if r.Policy == "delete" {
		msg = "Exact-instance destructive cleanup was approved and accepted."
	}
	return directResponse("delete", name, msg, nil, s.now()), nil
}

func (s *Service) deleteGitOps(ctx context.Context, p authz.Principal, t *platformv1alpha1.Tenant, r api.DeleteRequest, key, operationID string, subject events.Subject) (api.MutationResponse, error) {
	if key == "" {
		return api.MutationResponse{}, problem.Validation("A valid Idempotency-Key header is required.")
	}
	i := intent(t)
	if string(t.Spec.DeletionPolicy) != r.Policy {
		i.DeletionPolicy = r.Policy
		digest := desiredstate.Digest(key, desiredstate.Update, t.Name, &i)
		change, err := s.writer.Propose(ctx, desiredstate.Request{Operation: desiredstate.Update, TenantName: t.Name, Intent: &i, IdempotencyDigest: digest, ExpectedRevision: r.ExpectedDesiredRevision})
		if err != nil {
			return api.MutationResponse{}, err
		}
		change.Message = "Deletion policy change must merge and synchronize before removal can be proposed."
		return api.MutationResponse{Accepted: true, Change: change}, nil
	}
	if r.Policy == "delete" {
		if err := s.authorizer.Authorize(ctx, p, authz.TenantDeleteApprove, t.Spec.Owner.Team); err != nil {
			return api.MutationResponse{}, err
		}
		if r.ExactInstanceApproval == nil || r.ExactInstanceApproval.TenantUID != string(t.UID) || r.ExactInstanceApproval.Confirmation != t.Name {
			return api.MutationResponse{}, problem.New(409, "deletion_approval_required", "Approval must match the exact live Tenant UID and name.")
		}
		if err := s.audit(ctx, p, events.TenantDeleteApproved, operationID, subject, map[string]string{"deletionPolicy": "delete"}); err != nil {
			return api.MutationResponse{}, err
		}
		base := t.DeepCopy()
		if t.Annotations == nil {
			t.Annotations = map[string]string{}
		}
		t.Annotations[approvalAnnotation] = string(t.UID)
		if err := s.client.Patch(ctx, t, client.MergeFrom(base)); err != nil {
			return api.MutationResponse{}, err
		}
		if err := s.apiReader.Get(ctx, client.ObjectKey{Name: t.Name}, t); err != nil {
			return api.MutationResponse{}, err
		}
		if string(t.UID) != r.ExpectedUID || t.Annotations[approvalAnnotation] != string(t.UID) {
			return api.MutationResponse{}, problem.New(409, "conflict", "The Tenant changed while deletion was approved.")
		}
	}
	digest := desiredstate.Digest(key, desiredstate.Delete, t.Name, &i)
	change, err := s.writer.Propose(ctx, desiredstate.Request{Operation: desiredstate.Delete, TenantName: t.Name, Intent: &i, IdempotencyDigest: digest, ExpectedRevision: r.ExpectedDesiredRevision})
	if err != nil {
		return api.MutationResponse{}, err
	}
	return api.MutationResponse{Accepted: true, Change: change}, nil
}

func (s *Service) audit(ctx context.Context, p authz.Principal, typ events.Type, operationID string, subject events.Subject, details map[string]string) error {
	if s.events == nil {
		return problem.New(503, "dependency_unavailable", "Durable audit storage is unavailable.")
	}
	_, err := s.events.Append(ctx, events.Event{Category: events.Audit, Type: typ, Source: "platform-api", Outcome: "requested", Subject: subject, Actor: events.Actor{Kind: "human", ID: p.ID}, RequestID: api.RequestID(ctx), OperationID: operationID, Details: details, DedupeKey: events.MutationKey(operationID, typ)})
	if err != nil {
		return problem.New(503, "dependency_unavailable", "Durable audit storage is unavailable.")
	}
	return nil
}
func (s *Service) outcome(ctx context.Context, p authz.Principal, operationID string, subject events.Subject, typ events.Type, outcome, change string) error {
	_, err := s.events.Append(ctx, events.Event{Category: events.Audit, Type: typ, Source: "platform-api", Outcome: outcome, Subject: subject, Actor: events.Actor{Kind: "human", ID: p.ID}, RequestID: api.RequestID(ctx), OperationID: operationID, GitOpsChangeReference: change, DedupeKey: events.MutationKey(operationID, typ)})
	if err != nil {
		return problem.New(503, "dependency_unavailable", "The operation completed but durable outcome recording is unavailable; retry with the same idempotency key.")
	}
	if change != "" {
		for _, stateType := range []events.Type{events.GitOpsChangeProposed, events.GitOpsChangeAwaitingMerge} {
			if _, err = s.events.Append(ctx, events.Event{Category: events.GitOps, Type: stateType, Source: "github", Outcome: "observed", Subject: subject, Actor: events.Actor{Kind: "service", ID: "platform-api"}, OperationID: operationID, GitOpsChangeReference: change, DedupeKey: events.MutationKey(operationID, stateType)}); err != nil {
				return problem.New(503, "dependency_unavailable", "The GitOps change exists but durable change recording is unavailable; retry with the same idempotency key.")
			}
		}
	}
	return nil
}
func changeDetails(old, new api.TenantIntent) map[string]string {
	d := map[string]string{}
	if old.ResourceProfile != new.ResourceProfile {
		d["oldResourceProfile"] = old.ResourceProfile
		d["newResourceProfile"] = new.ResourceProfile
	}
	if old.NetworkProfile != new.NetworkProfile {
		d["oldNetworkProfile"] = old.NetworkProfile
		d["newNetworkProfile"] = new.NetworkProfile
	}
	if old.AccessProfile != new.AccessProfile {
		d["oldAccessProfile"] = old.AccessProfile
		d["newAccessProfile"] = new.AccessProfile
	}
	if old.DeletionPolicy != new.DeletionPolicy {
		d["oldDeletionPolicy"] = old.DeletionPolicy
		d["newDeletionPolicy"] = new.DeletionPolicy
	}
	return d
}
func directResponse(operation, name, message string, t *api.TenantDetail, now time.Time) api.MutationResponse {
	return api.MutationResponse{Accepted: true, Tenant: t, Change: api.TenantChange{ID: "direct-" + name, TenantID: name, Operation: operation, State: api.ChangeReconciled, Message: message, SubmittedAt: now}}
}

func validateIntent(i api.TenantIntent) error {
	fs := []problem.FieldError{}
	if i.Team == "" || len(i.Team) > 63 {
		fs = append(fs, problem.FieldError{Field: "intent.team", Message: "must be a valid team name"})
	}
	if !containsOrEmpty([]string{"development", "staging", "production"}, i.Environment) {
		fs = append(fs, problem.FieldError{Field: "intent.environment", Message: "is unsupported"})
	}
	if !containsOrEmpty([]string{"small", "medium", "large"}, i.ResourceProfile) {
		fs = append(fs, problem.FieldError{Field: "intent.resourceProfile", Message: "is unsupported"})
	}
	if !containsOrEmpty([]string{"restricted", "internal", "public-api"}, i.NetworkProfile) {
		fs = append(fs, problem.FieldError{Field: "intent.networkProfile", Message: "is unsupported"})
	}
	if !containsOrEmpty([]string{"read-only", "standard", "elevated-operations"}, i.AccessProfile) {
		fs = append(fs, problem.FieldError{Field: "intent.accessProfile", Message: "is unsupported"})
	}
	if !containsOrEmpty([]string{"retain", "delete"}, i.DeletionPolicy) {
		fs = append(fs, problem.FieldError{Field: "intent.deletionPolicy", Message: "is unsupported"})
	}
	if len(fs) > 0 {
		return problem.Validation("Tenant intent is invalid.", fs...)
	}
	return nil
}
func intent(t *platformv1alpha1.Tenant) api.TenantIntent {
	return api.TenantIntent{Team: t.Spec.Owner.Team, Environment: string(t.Spec.Environment), ResourceProfile: string(t.Spec.ResourceProfile), NetworkProfile: string(t.Spec.NetworkProfile), AccessProfile: string(t.Spec.AccessProfile), DeletionPolicy: string(t.Spec.DeletionPolicy)}
}
func summary(t *platformv1alpha1.Tenant) api.TenantSummary {
	ready := false
	attention := ""
	for _, c := range t.Status.Conditions {
		if c.Type == platformv1alpha1.ConditionReady {
			ready = c.Status == metav1.ConditionTrue
			if !ready {
				attention = c.Message
			}
		}
	}
	updated := t.CreationTimestamp.Time
	if !t.CreationTimestamp.IsZero() {
		updated = t.CreationTimestamp.Time
	}
	return api.TenantSummary{TenantIntent: intent(t), ID: t.Name, Name: t.Name, Phase: string(t.Status.Phase), Ready: ready, Attention: attention, UpdatedAt: updated}
}
func detail(t *platformv1alpha1.Tenant) api.TenantDetail {
	caps := make([]api.Capability, 0, len(t.Status.Conditions))
	for _, c := range t.Status.Conditions {
		caps = append(caps, api.Capability{Type: c.Type, State: string(c.Status), Reason: c.Reason, Explanation: c.Message, ObservedGeneration: c.ObservedGeneration, LastTransitionAt: c.LastTransitionTime.Time})
	}
	return api.TenantDetail{TenantSummary: summary(t), UID: string(t.UID), NamespaceName: t.Status.Namespace, Generation: t.Generation, ObservedGeneration: t.Status.ObservedGeneration, Capabilities: caps, ManagedCapabilities: []string{"Environment boundary", "Capacity guardrails", "Team access", "Connectivity policy"}}
}
