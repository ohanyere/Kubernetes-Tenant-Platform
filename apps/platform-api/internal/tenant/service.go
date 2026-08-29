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
}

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
func (s *Service) Create(ctx context.Context, p authz.Principal, r api.CreateRequest, key string) (api.TenantDetail, error) {
	if err := s.authorizer.Authorize(ctx, p, authz.TenantCreate, r.Intent.Team); err != nil {
		return api.TenantDetail{}, err
	}
	if err := validateIntent(r.Intent); err != nil {
		return api.TenantDetail{}, err
	}
	if key == "" || len(key) > 128 {
		return api.TenantDetail{}, problem.Validation("A valid Idempotency-Key header is required.")
	}
	name := r.Intent.Team + "-" + r.Intent.Environment
	hashBytes := sha256.Sum256([]byte(key + "\x00" + fmt.Sprintf("%v", r.Intent)))
	hash := hex.EncodeToString(hashBytes[:])
	t := platformv1alpha1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: name, Annotations: map[string]string{idempotencyAnnotation: hash}}, Spec: platformv1alpha1.TenantSpec{Owner: platformv1alpha1.TenantOwner{Team: r.Intent.Team}, Environment: platformv1alpha1.TenantEnvironment(r.Intent.Environment), ResourceProfile: platformv1alpha1.ResourceProfile(r.Intent.ResourceProfile), NetworkProfile: platformv1alpha1.NetworkProfile(r.Intent.NetworkProfile), AccessProfile: platformv1alpha1.AccessProfile(r.Intent.AccessProfile), DeletionPolicy: platformv1alpha1.TenantDeletionPolicy(r.Intent.DeletionPolicy)}}
	if err := s.client.Create(ctx, &t); err != nil {
		if apierrors.IsAlreadyExists(err) {
			var existing platformv1alpha1.Tenant
			if getErr := s.apiReader.Get(ctx, client.ObjectKey{Name: name}, &existing); getErr == nil && existing.Annotations[idempotencyAnnotation] == hash {
				return detail(&existing), nil
			}
		}
		return api.TenantDetail{}, err
	}
	return detail(&t), nil
}
func (s *Service) Update(ctx context.Context, p authz.Principal, name string, r api.UpdateRequest) (api.TenantDetail, error) {
	var t platformv1alpha1.Tenant
	if err := s.client.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
		return api.TenantDetail{}, err
	}
	if err := s.authorizer.Authorize(ctx, p, authz.TenantUpdate, t.Spec.Owner.Team); err != nil {
		return api.TenantDetail{}, err
	}
	if t.Generation != r.ExpectedGeneration {
		return api.TenantDetail{}, problem.New(409, "conflict", "The Tenant changed; refresh it before trying again.")
	}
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
		return api.TenantDetail{}, err
	}
	if err := s.client.Update(ctx, &t); err != nil {
		return api.TenantDetail{}, err
	}
	return detail(&t), nil
}
func (s *Service) Delete(ctx context.Context, p authz.Principal, name string, r api.DeleteRequest) (api.Accepted, error) {
	var t platformv1alpha1.Tenant
	if err := s.client.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
		return api.Accepted{}, err
	}
	if err := s.authorizer.Authorize(ctx, p, authz.TenantDeleteRequest, t.Spec.Owner.Team); err != nil {
		return api.Accepted{}, err
	}
	if string(t.UID) != r.ExpectedUID || r.ExpectedUID == "" {
		return api.Accepted{}, problem.New(409, "conflict", "The Tenant instance changed; refresh it before deletion.")
	}
	if r.Policy != "retain" && r.Policy != "delete" {
		return api.Accepted{}, problem.Validation("The deletion policy is invalid.")
	}
	if r.Policy != string(t.Spec.DeletionPolicy) {
		t.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicy(r.Policy)
		if err := s.client.Update(ctx, &t); err != nil {
			return api.Accepted{}, err
		}
	}
	if r.Policy == "delete" {
		if err := s.authorizer.Authorize(ctx, p, authz.TenantDeleteApprove, t.Spec.Owner.Team); err != nil {
			return api.Accepted{}, err
		}
		if r.ExactInstanceApproval == nil || r.ExactInstanceApproval.TenantUID != string(t.UID) || r.ExactInstanceApproval.Confirmation != t.Name {
			return api.Accepted{}, problem.New(409, "deletion_approval_required", "Approval must match the exact Tenant UID and name.")
		}
		base := t.DeepCopy()
		if t.Annotations == nil {
			t.Annotations = map[string]string{}
		}
		t.Annotations[approvalAnnotation] = string(t.UID)
		if err := s.client.Patch(ctx, &t, client.MergeFrom(base)); err != nil {
			return api.Accepted{}, err
		}
		if err := s.apiReader.Get(ctx, client.ObjectKey{Name: name}, &t); err != nil {
			return api.Accepted{}, err
		}
		if string(t.UID) != r.ExpectedUID || t.Annotations[approvalAnnotation] != string(t.UID) {
			return api.Accepted{}, problem.New(409, "conflict", "The Tenant changed while deletion was approved.")
		}
	}
	uid := types.UID(r.ExpectedUID)
	if err := s.client.Delete(ctx, &t, &client.DeleteOptions{Preconditions: &metav1.Preconditions{UID: &uid}}); err != nil {
		return api.Accepted{}, err
	}
	msg := "Tenant removal accepted; managed infrastructure will remain."
	if r.Policy == "delete" {
		msg = "Exact-instance destructive cleanup was approved and accepted."
	}
	return api.Accepted{Accepted: true, Message: msg}, nil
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
