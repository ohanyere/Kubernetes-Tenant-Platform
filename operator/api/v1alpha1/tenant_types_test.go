/*
Copyright 2026.

Licensed under the Apache License, Version 2.0 (the "License");
you may not use this file except in compliance with the License.
You may obtain a copy of the License at

    http://www.apache.org/licenses/LICENSE-2.0

Unless required by applicable law or agreed to in writing, software
distributed under the License is distributed on an "AS IS" BASIS,
WITHOUT WARRANTIES OR CONDITIONS OF ANY KIND, either express or implied.
See the License for the specific language governing permissions and
limitations under the License.
*/

package v1alpha1

import (
	"context"
	"os"
	"path/filepath"
	"testing"
	"time"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/envtest"
)

var (
	testClient client.Client
	testEnv    *envtest.Environment
)

func TestMain(m *testing.M) {
	testEnv = &envtest.Environment{
		CRDDirectoryPaths:        []string{filepath.Join("..", "..", "config", "crd", "bases")},
		ErrorIfCRDPathMissing:    true,
		ControlPlaneStartTimeout: 5 * time.Minute,
		ControlPlaneStopTimeout:  2 * time.Minute,
	}

	cfg, err := testEnv.Start()
	if err != nil {
		panic(err)
	}

	scheme := runtime.NewScheme()
	if err := AddToScheme(scheme); err != nil {
		panic(err)
	}
	testClient, err = client.New(cfg, client.Options{Scheme: scheme})
	if err != nil {
		panic(err)
	}

	code := m.Run()
	if err := testEnv.Stop(); err != nil {
		panic(err)
	}
	os.Exit(code)
}

func minimalTenant(name string) *Tenant {
	return &Tenant{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: TenantSpec{
			Owner:       TenantOwner{Team: "payments"},
			Environment: TenantEnvironmentDevelopment,
		},
	}
}

func TestTenantConstants(t *testing.T) {
	tests := map[string]string{
		"environment development": string(TenantEnvironmentDevelopment),
		"environment staging":     string(TenantEnvironmentStaging),
		"environment production":  string(TenantEnvironmentProduction),
		"resource small":          string(ResourceProfileSmall),
		"resource medium":         string(ResourceProfileMedium),
		"resource large":          string(ResourceProfileLarge),
		"network restricted":      string(NetworkProfileRestricted),
		"network internal":        string(NetworkProfileInternal),
		"network public API":      string(NetworkProfilePublicAPI),
		"access standard":         string(AccessProfileStandard),
		"access read only":        string(AccessProfileReadOnly),
		"access elevated":         string(AccessProfileElevatedOperations),
		"deletion retain":         string(TenantDeletionPolicyRetain),
		"deletion delete":         string(TenantDeletionPolicyDelete),
		"phase pending":           string(TenantPhasePending),
		"phase provisioning":      string(TenantPhaseProvisioning),
		"phase ready":             string(TenantPhaseReady),
		"phase degraded":          string(TenantPhaseDegraded),
		"phase terminating":       string(TenantPhaseTerminating),
	}
	want := map[string]string{
		"environment development": "development", "environment staging": "staging",
		"environment production": "production", "resource small": "small",
		"resource medium": "medium", "resource large": "large",
		"network restricted": "restricted", "network internal": "internal",
		"network public API": "public-api", "access standard": "standard",
		"access read only": "read-only", "access elevated": "elevated-operations",
		"deletion retain": "retain", "deletion delete": "delete",
		"phase pending": "Pending", "phase provisioning": "Provisioning",
		"phase ready": "Ready", "phase degraded": "Degraded",
		"phase terminating": "Terminating",
	}
	for name, got := range tests {
		if got != want[name] {
			t.Errorf("%s = %q, want %q", name, got, want[name])
		}
	}
}

func TestAPIServerDefaultsMinimalTenant(t *testing.T) {
	ctx := context.Background()
	tenant := minimalTenant("defaults-development")
	if err := testClient.Create(ctx, tenant); err != nil {
		t.Fatalf("create minimal Tenant: %v", err)
	}

	got := &Tenant{}
	if err := testClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, got); err != nil {
		t.Fatalf("get minimal Tenant: %v", err)
	}
	if got.Namespace != "" {
		t.Errorf("cluster-scoped Tenant namespace = %q, want empty", got.Namespace)
	}
	if got.Spec.ResourceProfile != ResourceProfileSmall ||
		got.Spec.NetworkProfile != NetworkProfileRestricted ||
		got.Spec.AccessProfile != AccessProfileStandard ||
		got.Spec.DeletionPolicy != TenantDeletionPolicyRetain {
		t.Errorf("API defaults = (%q, %q, %q, %q), want (small, restricted, standard, retain)",
			got.Spec.ResourceProfile, got.Spec.NetworkProfile, got.Spec.AccessProfile, got.Spec.DeletionPolicy)
	}
}

func TestAPIServerRejectsInvalidValues(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Tenant)
	}{
		{"environment", func(v *Tenant) { v.Spec.Environment = "banana" }},
		{"resource profile", func(v *Tenant) { v.Spec.ResourceProfile = "enormous" }},
		{"network profile", func(v *Tenant) { v.Spec.NetworkProfile = "unrestricted" }},
		{"access profile", func(v *Tenant) { v.Spec.AccessProfile = "root" }},
		{"deletion policy", func(v *Tenant) { v.Spec.DeletionPolicy = "destroy-now" }},
		{"uppercase team", func(v *Tenant) { v.Spec.Owner.Team = "PAYMENTS" }},
		{"team with spaces", func(v *Tenant) { v.Spec.Owner.Team = "payments team" }},
		{"team with underscore", func(v *Tenant) { v.Spec.Owner.Team = "payments_team" }},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tenant := minimalTenant("invalid-" + string(rune('a'+i)))
			tt.mutate(tenant)
			if err := testClient.Create(context.Background(), tenant); err == nil {
				t.Fatalf("expected API server to reject invalid %s", tt.name)
			}
		})
	}
}

func TestAPIServerRequiresIdentityFields(t *testing.T) {
	tests := []struct {
		name   string
		mutate func(*Tenant)
	}{
		{"owner", func(v *Tenant) { v.Spec.Owner = TenantOwner{} }},
		{"environment", func(v *Tenant) { v.Spec.Environment = "" }},
	}

	for i, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tenant := minimalTenant("missing-" + string(rune('a'+i)))
			tt.mutate(tenant)
			if err := testClient.Create(context.Background(), tenant); err == nil {
				t.Fatalf("expected API server to reject missing %s", tt.name)
			}
		})
	}
}

func TestTenantIsClusterScoped(t *testing.T) {
	ctx := context.Background()
	tenant := minimalTenant("namespaced-identity-development")
	tenant.Namespace = "arbitrary-container"
	if err := testClient.Create(ctx, tenant); err != nil {
		t.Fatalf("create cluster-scoped Tenant: %v", err)
	}

	got := &Tenant{}
	if err := testClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, got); err != nil {
		t.Fatalf("get cluster-scoped Tenant without namespace: %v", err)
	}
	if got.Namespace != "" {
		t.Fatalf("stored Tenant namespace = %q, want empty cluster-scoped identity", got.Namespace)
	}
}

func TestAPIServerEnforcesMutabilityContract(t *testing.T) {
	ctx := context.Background()

	t.Run("owner team is immutable", func(t *testing.T) {
		tenant := minimalTenant("immutable-team-development")
		if err := testClient.Create(ctx, tenant); err != nil {
			t.Fatalf("create Tenant: %v", err)
		}
		tenant.Spec.Owner.Team = "inventory"
		if err := testClient.Update(ctx, tenant); err == nil {
			t.Fatal("expected owner team update to be rejected")
		}
	})

	t.Run("environment is immutable", func(t *testing.T) {
		tenant := minimalTenant("immutable-environment-development")
		if err := testClient.Create(ctx, tenant); err != nil {
			t.Fatalf("create Tenant: %v", err)
		}
		tenant.Spec.Environment = TenantEnvironmentStaging
		if err := testClient.Update(ctx, tenant); err == nil {
			t.Fatal("expected environment update to be rejected")
		}
	})

	t.Run("profiles are mutable", func(t *testing.T) {
		tenant := minimalTenant("mutable-profiles-development")
		if err := testClient.Create(ctx, tenant); err != nil {
			t.Fatalf("create Tenant: %v", err)
		}
		tenant.Spec.ResourceProfile = ResourceProfileMedium
		tenant.Spec.NetworkProfile = NetworkProfileInternal
		tenant.Spec.AccessProfile = AccessProfileReadOnly
		if err := testClient.Update(ctx, tenant); err != nil {
			t.Fatalf("update mutable profiles: %v", err)
		}
	})

	t.Run("deletion policy is mutable", func(t *testing.T) {
		tenant := minimalTenant("mutable-deletion-policy")
		if err := testClient.Create(ctx, tenant); err != nil {
			t.Fatalf("create Tenant: %v", err)
		}
		tenant.Spec.DeletionPolicy = TenantDeletionPolicyDelete
		if err := testClient.Update(ctx, tenant); err != nil {
			t.Fatalf("update deletion policy: %v", err)
		}
	})
}

func TestStatusSubresourcePreservesSpec(t *testing.T) {
	ctx := context.Background()
	tenant := minimalTenant("status-development")
	if err := testClient.Create(ctx, tenant); err != nil {
		t.Fatalf("create Tenant: %v", err)
	}
	wantSpec := tenant.Spec

	tenant.Status = TenantStatus{
		ObservedGeneration: tenant.Generation,
		Phase:              TenantPhaseReady,
		Namespace:          tenant.Name,
		Conditions: []metav1.Condition{{
			Type:               "Ready",
			Status:             metav1.ConditionTrue,
			Reason:             "APITest",
			Message:            "Status subresource accepts controller-owned output",
			ObservedGeneration: tenant.Generation,
			LastTransitionTime: metav1.Now(),
		}},
	}
	if err := testClient.Status().Update(ctx, tenant); err != nil {
		t.Fatalf("update status subresource: %v", err)
	}

	got := &Tenant{}
	if err := testClient.Get(ctx, types.NamespacedName{Name: tenant.Name}, got); err != nil {
		t.Fatalf("get Tenant after status update: %v", err)
	}
	if got.Spec != wantSpec {
		t.Errorf("status update changed spec: got %#v, want %#v", got.Spec, wantSpec)
	}
	if got.Status.Phase != TenantPhaseReady || got.Status.Namespace != tenant.Name || len(got.Status.Conditions) != 1 {
		t.Errorf("status was not persisted: %#v", got.Status)
	}
}
