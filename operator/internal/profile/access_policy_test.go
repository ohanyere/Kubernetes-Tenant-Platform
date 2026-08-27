package profile

import (
	"slices"
	"testing"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
)

func TestAccessPoliciesAreLeastPrivilege(t *testing.T) {
	profiles := []platformv1alpha1.AccessProfile{
		platformv1alpha1.AccessProfileReadOnly,
		platformv1alpha1.AccessProfileStandard,
		platformv1alpha1.AccessProfileElevatedOperations,
	}
	for _, accessProfile := range profiles {
		t.Run(string(accessProfile), func(t *testing.T) {
			policy, err := ResolveAccessPolicy(accessProfile)
			if err != nil {
				t.Fatal(err)
			}
			if len(policy.Rules) == 0 {
				t.Fatal("policy has no rules")
			}
			for _, rule := range policy.Rules {
				if slices.Contains(rule.APIGroups, "*") {
					t.Errorf("wildcard API group in %#v", rule)
				}
				for _, forbidden := range []string{"*", "bind", "escalate", "impersonate"} {
					if slices.Contains(rule.Verbs, forbidden) {
						t.Errorf("forbidden verb %q in %#v", forbidden, rule)
					}
				}
				for _, forbidden := range []string{
					"*", "secrets", "roles", "rolebindings", "clusterroles", "clusterrolebindings",
					"namespaces", "nodes", "persistentvolumes", "storageclasses", "customresourcedefinitions",
					"resourcequotas", "limitranges", "networkpolicies",
					"validatingwebhookconfigurations", "mutatingwebhookconfigurations",
				} {
					if slices.Contains(rule.Resources, forbidden) {
						t.Errorf("forbidden resource %q in %#v", forbidden, rule)
					}
				}
			}
		})
	}
	if _, err := ResolveAccessPolicy("unknown"); err == nil {
		t.Fatal("unknown access profile must return an error")
	}
}

func TestAccessProfileCapabilities(t *testing.T) {
	readOnly, _ := ResolveAccessPolicy(platformv1alpha1.AccessProfileReadOnly)
	standard, _ := ResolveAccessPolicy(platformv1alpha1.AccessProfileStandard)
	elevated, _ := ResolveAccessPolicy(platformv1alpha1.AccessProfileElevatedOperations)
	if len(readOnly.Rules) != 5 || len(standard.Rules) != 7 || len(elevated.Rules) != 9 {
		t.Fatalf("unexpected rule counts: read-only=%d standard=%d elevated=%d", len(readOnly.Rules), len(standard.Rules), len(elevated.Rules))
	}
}
