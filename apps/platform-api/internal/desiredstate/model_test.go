package desiredstate

import (
	"example.invalid/kubernetes-tenant-platform/platform-api/internal/api"
	"strings"
	"testing"
)

func intent() api.TenantIntent {
	return api.TenantIntent{Team: "payments", Environment: "staging", ResourceProfile: "medium", NetworkProfile: "internal", AccessProfile: "standard", DeletionPolicy: "retain"}
}
func TestTenantPathIsDeterministicAndSafe(t *testing.T) {
	got, err := TenantPath("tenants", intent(), "payments-staging")
	if err != nil || got != "tenants/environments/staging/payments/payments-staging.yaml" {
		t.Fatalf("path=%q err=%v", got, err)
	}
	bad := intent()
	bad.Team = "../admin"
	if _, err = TenantPath("tenants", bad, "payments-staging"); err == nil {
		t.Fatal("path traversal accepted")
	}
	if _, err = TenantPath("/absolute", intent(), "payments-staging"); err == nil {
		t.Fatal("absolute root accepted")
	}
}
func TestManifestContainsOnlyTenantIntent(t *testing.T) {
	one, err := RenderManifest(intent(), "payments-staging")
	if err != nil {
		t.Fatal(err)
	}
	two, _ := RenderManifest(intent(), "payments-staging")
	if string(one) != string(two) {
		t.Fatal("serialization is unstable")
	}
	for _, forbidden := range []string{"status:", "uid:", "resourceVersion:", "generation:", "managedFields:", "finalizers:", "annotations:", "Namespace", "ResourceQuota", "RoleBinding", "NetworkPolicy"} {
		if strings.Contains(string(one), forbidden) {
			t.Fatalf("manifest contains %q", forbidden)
		}
	}
}
func TestBranchAndDigestAreIdempotent(t *testing.T) {
	i := intent()
	d1 := Digest("request", "create", "payments-staging", &i)
	d2 := Digest("request", "create", "payments-staging", &i)
	if d1 != d2 || Branch(Create, "payments-staging", d1) != Branch(Create, "payments-staging", d2) {
		t.Fatal("change identity is unstable")
	}
}
