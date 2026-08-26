package profile

import (
	"fmt"

	rbacv1 "k8s.io/api/rbac/v1"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
)

// AccessPolicy is the centrally owned Kubernetes meaning of an access profile.
type AccessPolicy struct {
	Rules []rbacv1.PolicyRule
}

// ResolveAccessPolicy returns a fresh least-privilege policy for the profile.
func ResolveAccessPolicy(profile platformv1alpha1.AccessProfile) (AccessPolicy, error) {
	read := []string{"get", "list", "watch"}
	manage := []string{"get", "list", "watch", "create", "update", "patch", "delete"}

	var rules []rbacv1.PolicyRule
	switch profile {
	case platformv1alpha1.AccessProfileReadOnly:
		rules = []rbacv1.PolicyRule{
			rule("", []string{"pods", "services", "endpoints", "configmaps", "events"}, read),
			rule("", []string{"pods/log"}, []string{"get"}),
			rule("apps", []string{"deployments", "replicasets", "statefulsets", "daemonsets"}, read),
			rule("batch", []string{"jobs", "cronjobs"}, read),
			rule("networking.k8s.io", []string{"ingresses"}, read),
		}
	case platformv1alpha1.AccessProfileStandard, platformv1alpha1.AccessProfileElevatedOperations:
		rules = []rbacv1.PolicyRule{
			rule("", []string{"pods"}, []string{"get", "list", "watch", "delete"}),
			rule("", []string{"pods/log"}, []string{"get"}),
			rule("", []string{"pods/portforward"}, []string{"create"}),
			rule("", []string{"services", "configmaps"}, manage),
			rule("apps", []string{"deployments", "replicasets", "statefulsets", "daemonsets"}, manage),
			rule("batch", []string{"jobs", "cronjobs"}, manage),
			rule("networking.k8s.io", []string{"ingresses"}, manage),
		}
		if profile == platformv1alpha1.AccessProfileElevatedOperations {
			rules = append(rules,
				rule("", []string{"pods/exec"}, []string{"create"}),
				rule("apps", []string{"deployments/scale", "statefulsets/scale"}, []string{"get", "update", "patch"}),
			)
		}
	default:
		return AccessPolicy{}, fmt.Errorf("unsupported access profile %q", profile)
	}
	return AccessPolicy{Rules: rules}, nil
}

func rule(apiGroup string, resources, verbs []string) rbacv1.PolicyRule {
	return rbacv1.PolicyRule{APIGroups: []string{apiGroup}, Resources: resources, Verbs: verbs}
}
