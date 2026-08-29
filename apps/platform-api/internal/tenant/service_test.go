package tenant

import (
	"context"
	"errors"
	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/authz"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/desiredstate"
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/events"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	"testing"
)

type recordingWriter struct{ requests []desiredstate.Request }

func (w *recordingWriter) Propose(_ context.Context, r desiredstate.Request) (api.TenantChange, error) {
	w.requests = append(w.requests, r)
	return api.TenantChange{ID: "pr-1", TenantID: r.TenantName, Operation: string(r.Operation), State: api.ChangeAwaitingMerge, Message: "awaiting merge"}, nil
}

type flakyStore struct {
	*events.MemoryStore
	calls, failAt int
}

func (s *flakyStore) Append(ctx context.Context, e events.Event) (events.Event, error) {
	s.calls++
	if s.calls == s.failAt {
		return events.Event{}, errors.New("database unavailable")
	}
	return s.MemoryStore.Append(ctx, e)
}

func fixture(t *testing.T, objects ...runtime.Object) (*Service, authz.Principal) {
	t.Helper()
	scheme := runtime.NewScheme()
	if err := platformv1alpha1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	c := fake.NewClientBuilder().WithScheme(scheme).WithRuntimeObjects(objects...).Build()
	p := authz.Principal{ID: "admin", Role: "platform-admin", Teams: []string{"checkout"}, Actions: map[authz.Action]bool{authz.TenantList: true, authz.TenantRead: true, authz.TenantCreate: true, authz.TenantUpdate: true, authz.TenantDeleteRequest: true, authz.TenantDeleteApprove: true}}
	return New(c, authz.StaticAuthorizer{}).WithEventStore(events.NewMemoryStore()), p
}
func sample(name, team string) *platformv1alpha1.Tenant {
	return &platformv1alpha1.Tenant{ObjectMeta: metav1.ObjectMeta{Name: name, UID: types.UID("uid-" + name), Generation: 2, CreationTimestamp: metav1.Now()}, Spec: platformv1alpha1.TenantSpec{Owner: platformv1alpha1.TenantOwner{Team: team}, Environment: platformv1alpha1.TenantEnvironmentDevelopment, ResourceProfile: platformv1alpha1.ResourceProfileSmall, NetworkProfile: platformv1alpha1.NetworkProfileRestricted, AccessProfile: platformv1alpha1.AccessProfileStandard, DeletionPolicy: platformv1alpha1.TenantDeletionPolicyRetain}, Status: platformv1alpha1.TenantStatus{Phase: platformv1alpha1.TenantPhaseReady, ObservedGeneration: 2, Conditions: []metav1.Condition{{Type: "Ready", Status: metav1.ConditionTrue, Reason: "Ready", Message: "All capabilities are ready", LastTransitionTime: metav1.Now()}}}}
}
func TestListFiltersSortsAndPaginates(t *testing.T) {
	s, p := fixture(t, sample("checkout-development", "checkout"), sample("catalog-development", "catalog"))
	r, err := s.List(context.Background(), p, api.ListRequest{Search: "development", PageSize: 1, SortField: "name", SortDirection: "asc"})
	if err != nil || r.Page.Total != 2 || len(r.Items) != 1 || r.Page.NextCursor == "" {
		t.Fatalf("unexpected first page: %#v %v", r, err)
	}
	r2, err := s.List(context.Background(), p, api.ListRequest{Search: "development", PageSize: 1, SortField: "name", SortDirection: "asc", Cursor: r.Page.NextCursor})
	if err != nil || r2.Items[0].Name == r.Items[0].Name || r2.Page.PreviousCursor == "" {
		t.Fatalf("unexpected second page: %#v %v", r2, err)
	}
}
func TestCreateIsIdempotentAndRejectsKeyReuseForDifferentIntent(t *testing.T) {
	s, p := fixture(t)
	req := api.CreateRequest{Intent: api.TenantIntent{Team: "checkout", Environment: "development", ResourceProfile: "small", NetworkProfile: "restricted", AccessProfile: "standard", DeletionPolicy: "retain"}}
	one, err := s.Create(context.Background(), p, req, "request-1")
	if err != nil {
		t.Fatal(err)
	}
	two, err := s.Create(context.Background(), p, req, "request-1")
	if err != nil || one.Tenant == nil || two.Tenant == nil || one.Tenant.Name != two.Tenant.Name {
		t.Fatalf("retry failed: %v", err)
	}
	req.Intent.ResourceProfile = "large"
	if _, err = s.Create(context.Background(), p, req, "request-1"); err == nil {
		t.Fatal("different intent silently reused existing Tenant")
	}
}
func TestUpdateUsesExpectedGeneration(t *testing.T) {
	s, p := fixture(t, sample("checkout-development", "checkout"))
	var v = "large"
	req := api.UpdateRequest{ExpectedGeneration: 1}
	req.Changes.ResourceProfile = &v
	if _, err := s.Update(context.Background(), p, "checkout-development", req, "update-1"); err == nil {
		t.Fatal("stale generation accepted")
	}
	req.ExpectedGeneration = 2
	got, err := s.Update(context.Background(), p, "checkout-development", req, "update-1")
	if err != nil || got.Tenant == nil || got.Tenant.ResourceProfile != "large" {
		t.Fatalf("update failed: %#v %v", got, err)
	}
}
func TestRetainAndDestructiveDeleteSafety(t *testing.T) {
	ctx := context.Background()
	retain := sample("checkout-development", "checkout")
	s, p := fixture(t, retain)
	if _, err := s.Delete(ctx, p, retain.Name, api.DeleteRequest{ExpectedUID: string(retain.UID), Policy: "retain"}, "delete-1"); err != nil {
		t.Fatal(err)
	}
	destructive := sample("checkout-staging", "checkout")
	destructive.Spec.Environment = platformv1alpha1.TenantEnvironmentStaging
	destructive.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicyDelete
	s, p = fixture(t, destructive)
	req := api.DeleteRequest{ExpectedUID: string(destructive.UID), Policy: "delete"}
	if _, err := s.Delete(ctx, p, destructive.Name, req, "delete-2"); err == nil {
		t.Fatal("missing exact-instance approval accepted")
	}
	req.ExactInstanceApproval = &struct {
		TenantUID    string `json:"tenantUid"`
		Confirmation string `json:"confirmation"`
	}{string(destructive.UID), destructive.Name}
	if _, err := s.Delete(ctx, p, destructive.Name, req, "delete-2"); err != nil {
		t.Fatal(err)
	}
}

func TestDeletionRequestTranslatesSelectedPolicy(t *testing.T) {
	tenant := sample("checkout-staging", "checkout")
	tenant.Spec.Environment = platformv1alpha1.TenantEnvironmentStaging
	s, p := fixture(t, tenant)
	req := api.DeleteRequest{ExpectedUID: string(tenant.UID), Policy: "delete"}
	req.ExactInstanceApproval = &struct {
		TenantUID    string `json:"tenantUid"`
		Confirmation string `json:"confirmation"`
	}{string(tenant.UID), tenant.Name}
	if _, err := s.Delete(context.Background(), p, tenant.Name, req, "delete-3"); err != nil {
		t.Fatal(err)
	}
}

func TestGitOpsUpdateProposesIntentWithoutMutatingLiveSpec(t *testing.T) {
	tenant := sample("checkout-development", "checkout")
	s, p := fixture(t, tenant)
	w := &recordingWriter{}
	s.WithWriter(w)
	large := "large"
	req := api.UpdateRequest{ExpectedGeneration: tenant.Generation, ExpectedDesiredRevision: "manifest-sha"}
	req.Changes.ResourceProfile = &large
	result, err := s.Update(context.Background(), p, tenant.Name, req, "update-key")
	if err != nil || result.Change.State != api.ChangeAwaitingMerge || len(w.requests) != 1 {
		t.Fatalf("result=%#v requests=%#v err=%v", result, w.requests, err)
	}
	if w.requests[0].ExpectedRevision != "manifest-sha" || w.requests[0].Intent.ResourceProfile != "large" {
		t.Fatalf("proposal=%#v", w.requests[0])
	}
	got, err := s.Get(context.Background(), p, tenant.Name)
	if err != nil || got.ResourceProfile != "small" {
		t.Fatalf("GitOps update mutated live spec: %#v %v", got, err)
	}
}

func TestGitOpsRetainDeleteOnlyProposesManifestRemoval(t *testing.T) {
	tenant := sample("checkout-development", "checkout")
	s, p := fixture(t, tenant)
	w := &recordingWriter{}
	s.WithWriter(w)
	_, err := s.Delete(context.Background(), p, tenant.Name, api.DeleteRequest{ExpectedUID: string(tenant.UID), ExpectedDesiredRevision: "sha", Policy: "retain"}, "delete-key")
	if err != nil || len(w.requests) != 1 || w.requests[0].Operation != desiredstate.Delete || w.requests[0].ExpectedRevision != "sha" {
		t.Fatalf("requests=%#v err=%v", w.requests, err)
	}
	if _, err = s.Get(context.Background(), p, tenant.Name); err != nil {
		t.Fatalf("GitOps removal directly deleted live Tenant: %v", err)
	}
}

func TestGitOpsDestructiveDeleteRequiresPolicyConvergenceBeforeApproval(t *testing.T) {
	tenant := sample("checkout-development", "checkout")
	s, p := fixture(t, tenant)
	w := &recordingWriter{}
	s.WithWriter(w)
	approval := &struct {
		TenantUID    string `json:"tenantUid"`
		Confirmation string `json:"confirmation"`
	}{TenantUID: string(tenant.UID), Confirmation: tenant.Name}
	result, err := s.Delete(context.Background(), p, tenant.Name, api.DeleteRequest{ExpectedUID: string(tenant.UID), Policy: "delete", ExactInstanceApproval: approval}, "delete-key")
	if err != nil || len(w.requests) != 1 || w.requests[0].Operation != desiredstate.Update || result.Change.Operation != "update" {
		t.Fatalf("unsafe sequence result=%#v requests=%#v err=%v", result, w.requests, err)
	}
	got, err := s.Get(context.Background(), p, tenant.Name)
	if err != nil || got.DeletionPolicy != "retain" {
		t.Fatalf("policy was directly mutated: %#v %v", got, err)
	}
}

func TestAuditFailurePreventsGitOpsMutation(t *testing.T) {
	s, p := fixture(t)
	w := &recordingWriter{}
	s.WithWriter(w).WithEventStore(&flakyStore{MemoryStore: events.NewMemoryStore(), failAt: 1})
	req := api.CreateRequest{Intent: api.TenantIntent{Team: "checkout", Environment: "development", ResourceProfile: "small", NetworkProfile: "restricted", AccessProfile: "standard", DeletionPolicy: "retain"}}
	if _, err := s.Create(context.Background(), p, req, "audit-failure"); err == nil {
		t.Fatal("mutation proceeded without durable request audit")
	}
	if len(w.requests) != 0 {
		t.Fatalf("GitOps side effect occurred: %#v", w.requests)
	}
}

func TestRetryRepairsMissingOutcomeWithoutDuplicateChange(t *testing.T) {
	s, p := fixture(t)
	w := &recordingWriter{}
	store := &flakyStore{MemoryStore: events.NewMemoryStore(), failAt: 2}
	s.WithWriter(w).WithEventStore(store)
	req := api.CreateRequest{Intent: api.TenantIntent{Team: "checkout", Environment: "development", ResourceProfile: "small", NetworkProfile: "restricted", AccessProfile: "standard", DeletionPolicy: "retain"}}
	if _, err := s.Create(context.Background(), p, req, "repair-key"); err == nil {
		t.Fatal("missing outcome was not surfaced")
	}
	store.failAt = 0
	if _, err := s.Create(context.Background(), p, req, "repair-key"); err != nil {
		t.Fatal(err)
	}
	page, err := store.List(context.Background(), events.Filter{Limit: 20})
	if err != nil {
		t.Fatal(err)
	}
	if len(w.requests) != 2 || len(page.Items) != 4 {
		t.Fatalf("requests=%d events=%#v", len(w.requests), page.Items)
	}
}

func TestDestructiveApprovalAuditFailsBeforeLivePatch(t *testing.T) {
	tenant := sample("checkout-staging", "checkout")
	tenant.Spec.Environment = platformv1alpha1.TenantEnvironmentStaging
	tenant.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicyDelete
	s, p := fixture(t, tenant)
	w := &recordingWriter{}
	s.WithWriter(w).WithEventStore(&flakyStore{MemoryStore: events.NewMemoryStore(), failAt: 2})
	approval := &struct {
		TenantUID    string `json:"tenantUid"`
		Confirmation string `json:"confirmation"`
	}{TenantUID: string(tenant.UID), Confirmation: tenant.Name}
	_, err := s.Delete(context.Background(), p, tenant.Name, api.DeleteRequest{ExpectedUID: string(tenant.UID), Policy: "delete", ExactInstanceApproval: approval}, "approval-key")
	if err == nil {
		t.Fatal("approval proceeded without durable audit")
	}
	got, readErr := s.Get(context.Background(), p, tenant.Name)
	if readErr != nil {
		t.Fatal(readErr)
	}
	var live platformv1alpha1.Tenant
	if err = s.apiReader.Get(context.Background(), client.ObjectKey{Name: got.Name}, &live); err != nil {
		t.Fatal(err)
	}
	if live.Annotations[approvalAnnotation] != "" || len(w.requests) != 0 {
		t.Fatalf("approval patched or Git changed: annotations=%#v requests=%#v", live.Annotations, w.requests)
	}
}
