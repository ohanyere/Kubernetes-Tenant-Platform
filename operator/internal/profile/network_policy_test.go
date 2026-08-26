package profile

import (
	"testing"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
)

func TestResolveNetworkPolicy(t *testing.T) {
	restricted, err := ResolveNetworkPolicy(platformv1alpha1.NetworkProfileRestricted, "payments", platformv1alpha1.TenantEnvironmentProduction)
	if err != nil || len(restricted.Ingress) != 0 || len(restricted.Egress) != 0 {
		t.Fatalf("restricted policy = %#v, %v", restricted, err)
	}
	internal, err := ResolveNetworkPolicy(platformv1alpha1.NetworkProfileInternal, "payments", platformv1alpha1.TenantEnvironmentProduction)
	if err != nil || len(internal.Ingress) != 1 || len(internal.Egress) != 1 {
		t.Fatalf("internal policy = %#v, %v", internal, err)
	}
	labels := internal.Ingress[0].From[0].NamespaceSelector.MatchLabels
	if labels[ManagedByLabel] != ManagedByValue || labels[TenantTeamLabel] != "payments" || labels[TenantEnvLabel] != "production" || len(labels) != 3 {
		t.Fatalf("internal selector = %#v", labels)
	}
	publicAPI, err := ResolveNetworkPolicy(platformv1alpha1.NetworkProfilePublicAPI, "payments", platformv1alpha1.TenantEnvironmentProduction)
	if err != nil || len(publicAPI.Ingress) != 2 || len(publicAPI.Egress) != 1 {
		t.Fatalf("public-api policy = %#v, %v", publicAPI, err)
	}
	if got := publicAPI.Ingress[1].From[0].NamespaceSelector.MatchLabels[NetworkRoleLabel]; got != IngressNetworkRole {
		t.Fatalf("trusted ingress role = %q", got)
	}
	if _, err := ResolveNetworkPolicy("unknown", "payments", platformv1alpha1.TenantEnvironmentProduction); err == nil {
		t.Fatal("unknown network profile must return an error")
	}
}
