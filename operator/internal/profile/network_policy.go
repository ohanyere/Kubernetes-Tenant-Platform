package profile

import (
	"fmt"

	networkingv1 "k8s.io/api/networking/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
)

const (
	ManagedByLabel     = "app.kubernetes.io/managed-by"
	ManagedByValue     = "kubernetes-tenant-platform"
	TenantTeamLabel    = "platform.example.io/team"
	TenantEnvLabel     = "platform.example.io/environment"
	NetworkRoleLabel   = "platform.example.io/network-role"
	IngressNetworkRole = "ingress"
)

// NetworkPolicySet contains the profile-specific connectivity contribution.
type NetworkPolicySet struct {
	Ingress []networkingv1.NetworkPolicyIngressRule
	Egress  []networkingv1.NetworkPolicyEgressRule
}

// ResolveNetworkPolicy returns the additional connectivity for a profile.
func ResolveNetworkPolicy(networkProfile platformv1alpha1.NetworkProfile, team string, environment platformv1alpha1.TenantEnvironment) (NetworkPolicySet, error) {
	if networkProfile == platformv1alpha1.NetworkProfileRestricted {
		return NetworkPolicySet{Ingress: []networkingv1.NetworkPolicyIngressRule{}, Egress: []networkingv1.NetworkPolicyEgressRule{}}, nil
	}
	if networkProfile != platformv1alpha1.NetworkProfileInternal && networkProfile != platformv1alpha1.NetworkProfilePublicAPI {
		return NetworkPolicySet{}, fmt.Errorf("unsupported network profile %q", networkProfile)
	}
	peer := networkingv1.NetworkPolicyPeer{NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{
		ManagedByLabel: ManagedByValue, TenantTeamLabel: team, TenantEnvLabel: string(environment),
	}}}
	policy := NetworkPolicySet{
		Ingress: []networkingv1.NetworkPolicyIngressRule{{From: []networkingv1.NetworkPolicyPeer{peer}}},
		Egress:  []networkingv1.NetworkPolicyEgressRule{{To: []networkingv1.NetworkPolicyPeer{peer}}},
	}
	if networkProfile == platformv1alpha1.NetworkProfilePublicAPI {
		policy.Ingress = append(policy.Ingress, networkingv1.NetworkPolicyIngressRule{From: []networkingv1.NetworkPolicyPeer{{
			NamespaceSelector: &metav1.LabelSelector{MatchLabels: map[string]string{NetworkRoleLabel: IngressNetworkRole}},
		}}})
	}
	return policy, nil
}
