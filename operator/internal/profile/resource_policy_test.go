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
	"testing"

	corev1 "k8s.io/api/core/v1"
	"k8s.io/apimachinery/pkg/api/resource"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
)

func TestResolveResourcePolicy(t *testing.T) {
	tests := []struct {
		profile platformv1alpha1.ResourceProfile
		quota   map[corev1.ResourceName]string
		request map[corev1.ResourceName]string
		limit   map[corev1.ResourceName]string
	}{
		{platformv1alpha1.ResourceProfileSmall,
			map[corev1.ResourceName]string{corev1.ResourceRequestsCPU: "2", corev1.ResourceRequestsMemory: "4Gi", corev1.ResourceLimitsCPU: "4", corev1.ResourceLimitsMemory: "8Gi", corev1.ResourcePods: "20"},
			map[corev1.ResourceName]string{corev1.ResourceCPU: "100m", corev1.ResourceMemory: "128Mi"},
			map[corev1.ResourceName]string{corev1.ResourceCPU: "500m", corev1.ResourceMemory: "512Mi"}},
		{platformv1alpha1.ResourceProfileMedium,
			map[corev1.ResourceName]string{corev1.ResourceRequestsCPU: "8", corev1.ResourceRequestsMemory: "16Gi", corev1.ResourceLimitsCPU: "16", corev1.ResourceLimitsMemory: "32Gi", corev1.ResourcePods: "75"},
			map[corev1.ResourceName]string{corev1.ResourceCPU: "250m", corev1.ResourceMemory: "256Mi"},
			map[corev1.ResourceName]string{corev1.ResourceCPU: "1", corev1.ResourceMemory: "1Gi"}},
		{platformv1alpha1.ResourceProfileLarge,
			map[corev1.ResourceName]string{corev1.ResourceRequestsCPU: "24", corev1.ResourceRequestsMemory: "48Gi", corev1.ResourceLimitsCPU: "48", corev1.ResourceLimitsMemory: "96Gi", corev1.ResourcePods: "200"},
			map[corev1.ResourceName]string{corev1.ResourceCPU: "500m", corev1.ResourceMemory: "512Mi"},
			map[corev1.ResourceName]string{corev1.ResourceCPU: "2", corev1.ResourceMemory: "2Gi"}},
	}

	for _, test := range tests {
		t.Run(string(test.profile), func(t *testing.T) {
			got, err := ResolveResourcePolicy(test.profile)
			if err != nil {
				t.Fatal(err)
			}
			assertQuantities(t, got.Quota, test.quota)
			assertQuantities(t, got.DefaultRequest, test.request)
			assertQuantities(t, got.Default, test.limit)
		})
	}

	if _, err := ResolveResourcePolicy("unknown"); err == nil {
		t.Fatal("unknown profile must return an error")
	}
}

func assertQuantities(t *testing.T, got corev1.ResourceList, want map[corev1.ResourceName]string) {
	t.Helper()
	if len(got) != len(want) {
		t.Fatalf("resource count = %d, want %d", len(got), len(want))
	}
	for name, value := range want {
		quantity, ok := got[name]
		if !ok || quantity.Cmp(resource.MustParse(value)) != 0 {
			t.Errorf("%s = %v, want %s", name, quantity.String(), value)
		}
	}
}
