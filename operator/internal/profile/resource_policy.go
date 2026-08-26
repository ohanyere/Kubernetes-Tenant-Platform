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

package profile

import (
	"fmt"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
)

// ResourcePolicy is the centrally owned capacity meaning of a public profile.
type ResourcePolicy struct {
	Quota          corev1.ResourceList
	DefaultRequest corev1.ResourceList
	Default        corev1.ResourceList
}

// ResolveResourcePolicy returns a fresh policy for a supported profile.
func ResolveResourcePolicy(profile platformv1alpha1.ResourceProfile) (ResourcePolicy, error) {
	switch profile {
	case platformv1alpha1.ResourceProfileSmall:
		return policy("2", "4Gi", "4", "8Gi", "20", "100m", "128Mi", "500m", "512Mi"), nil
	case platformv1alpha1.ResourceProfileMedium:
		return policy("8", "16Gi", "16", "32Gi", "75", "250m", "256Mi", "1", "1Gi"), nil
	case platformv1alpha1.ResourceProfileLarge:
		return policy("24", "48Gi", "48", "96Gi", "200", "500m", "512Mi", "2", "2Gi"), nil
	default:
		return ResourcePolicy{}, fmt.Errorf("unsupported resource profile %q", profile)
	}
}

func policy(requestCPU, requestMemory, limitCPU, limitMemory, pods,
	defaultRequestCPU, defaultRequestMemory, defaultCPU, defaultMemory string,
) ResourcePolicy {
	return ResourcePolicy{
		Quota: corev1.ResourceList{
			corev1.ResourceRequestsCPU:    resource.MustParse(requestCPU),
			corev1.ResourceRequestsMemory: resource.MustParse(requestMemory),
			corev1.ResourceLimitsCPU:      resource.MustParse(limitCPU),
			corev1.ResourceLimitsMemory:   resource.MustParse(limitMemory),
			corev1.ResourcePods:           resource.MustParse(pods),
		},
		DefaultRequest: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(defaultRequestCPU),
			corev1.ResourceMemory: resource.MustParse(defaultRequestMemory),
		},
		Default: corev1.ResourceList{
			corev1.ResourceCPU:    resource.MustParse(defaultCPU),
			corev1.ResourceMemory: resource.MustParse(defaultMemory),
		},
	}
}
