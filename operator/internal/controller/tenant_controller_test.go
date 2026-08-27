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

package controller

import (
	"context"
	"errors"
	"fmt"
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	networkingv1 "k8s.io/api/networking/v1"
	rbacv1 "k8s.io/api/rbac/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/runtime/schema"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/operator/internal/lifecycle"
	"example.invalid/kubernetes-tenant-platform/operator/internal/profile"
	platformsecurity "example.invalid/kubernetes-tenant-platform/operator/internal/security"
)

type failingGetClient struct {
	client.Client
	err error
}

func (c failingGetClient) Get(context.Context, client.ObjectKey, client.Object, ...client.GetOption) error {
	return c.err
}

type observingClient struct {
	client.Client
	tenantName string
	observed   chan struct{}
	once       sync.Once
}

type recordingDeleteClient struct {
	client.Client
	deleted       []client.ObjectKey
	preconditions []*metav1.Preconditions
}

func (c *recordingDeleteClient) Delete(ctx context.Context, object client.Object, opts ...client.DeleteOption) error {
	c.deleted = append(c.deleted, client.ObjectKeyFromObject(object))
	options := (&client.DeleteOptions{}).ApplyOptions(opts)
	c.preconditions = append(c.preconditions, options.Preconditions)
	return c.Client.Delete(ctx, object, opts...)
}

type countingReader struct {
	client.Reader
	gets int
}

func (r *countingReader) Get(ctx context.Context, key client.ObjectKey, object client.Object, opts ...client.GetOption) error {
	r.gets++
	return r.Reader.Get(ctx, key, object, opts...)
}

type writeCountingClient struct {
	client.Client
	creates, updates, patches, deletes, statusWrites int
}

func (c *writeCountingClient) Create(ctx context.Context, object client.Object, opts ...client.CreateOption) error {
	c.creates++
	return c.Client.Create(ctx, object, opts...)
}
func (c *writeCountingClient) Update(ctx context.Context, object client.Object, opts ...client.UpdateOption) error {
	c.updates++
	return c.Client.Update(ctx, object, opts...)
}
func (c *writeCountingClient) Patch(ctx context.Context, object client.Object, patch client.Patch, opts ...client.PatchOption) error {
	c.patches++
	return c.Client.Patch(ctx, object, patch, opts...)
}
func (c *writeCountingClient) Delete(ctx context.Context, object client.Object, opts ...client.DeleteOption) error {
	c.deletes++
	return c.Client.Delete(ctx, object, opts...)
}
func (c *writeCountingClient) Status() client.SubResourceWriter {
	return &countingStatusWriter{SubResourceWriter: c.Client.Status(), writes: &c.statusWrites}
}
func (c *writeCountingClient) totalWrites() int {
	return c.creates + c.updates + c.patches + c.deletes + c.statusWrites
}

type countingStatusWriter struct {
	client.SubResourceWriter
	writes *int
}

func (w *countingStatusWriter) Create(ctx context.Context, object client.Object, subResource client.Object, opts ...client.SubResourceCreateOption) error {
	(*w.writes)++
	return w.SubResourceWriter.Create(ctx, object, subResource, opts...)
}
func (w *countingStatusWriter) Update(ctx context.Context, object client.Object, opts ...client.SubResourceUpdateOption) error {
	(*w.writes)++
	return w.SubResourceWriter.Update(ctx, object, opts...)
}
func (w *countingStatusWriter) Patch(ctx context.Context, object client.Object, patch client.Patch, opts ...client.SubResourcePatchOption) error {
	(*w.writes)++
	return w.SubResourceWriter.Patch(ctx, object, patch, opts...)
}

type createRaceClient struct {
	client.Client
	key      client.ObjectKey
	missOnce bool
}

func (c *createRaceClient) Get(ctx context.Context, key client.ObjectKey, object client.Object, opts ...client.GetOption) error {
	if _, ok := object.(*corev1.ResourceQuota); ok && key == c.key && !c.missOnce {
		c.missOnce = true
		return apierrors.NewNotFound(schema.GroupResource{Resource: "resourcequotas"}, key.Name)
	}
	return c.Client.Get(ctx, key, object, opts...)
}

func (c *createRaceClient) Create(ctx context.Context, object client.Object, opts ...client.CreateOption) error {
	if _, ok := object.(*corev1.ResourceQuota); ok && client.ObjectKeyFromObject(object) == c.key && c.missOnce {
		return apierrors.NewAlreadyExists(schema.GroupResource{Resource: "resourcequotas"}, c.key.Name)
	}
	return c.Client.Create(ctx, object, opts...)
}

func (c *observingClient) Get(ctx context.Context, key client.ObjectKey, obj client.Object, opts ...client.GetOption) error {
	err := c.Client.Get(ctx, key, obj, opts...)
	if err == nil && key.Name == c.tenantName {
		if _, ok := obj.(*platformv1alpha1.Tenant); ok {
			c.once.Do(func() { close(c.observed) })
		}
	}
	return err
}

func tenantForTest(name string) *platformv1alpha1.Tenant {
	return &platformv1alpha1.Tenant{
		ObjectMeta: metav1.ObjectMeta{Name: name},
		Spec: platformv1alpha1.TenantSpec{
			Owner:           platformv1alpha1.TenantOwner{Team: "payments"},
			Environment:     platformv1alpha1.TenantEnvironmentProduction,
			ResourceProfile: platformv1alpha1.ResourceProfileMedium,
			NetworkProfile:  platformv1alpha1.NetworkProfileRestricted,
			AccessProfile:   platformv1alpha1.AccessProfileStandard,
		},
	}
}

func fakeReconciler(objects ...client.Object) *TenantReconciler {
	testScheme := runtime.NewScheme()
	Expect(platformv1alpha1.AddToScheme(testScheme)).To(Succeed())
	Expect(corev1.AddToScheme(testScheme)).To(Succeed())
	Expect(rbacv1.AddToScheme(testScheme)).To(Succeed())
	Expect(networkingv1.AddToScheme(testScheme)).To(Succeed())
	for _, object := range objects {
		if tenant, ok := object.(*platformv1alpha1.Tenant); ok && tenant.UID == "" {
			tenant.UID = types.UID("uid-" + tenant.Name)
		}
	}
	testClient := fake.NewClientBuilder().WithScheme(testScheme).WithStatusSubresource(&platformv1alpha1.Tenant{}).WithObjects(objects...).Build()
	return &TenantReconciler{Client: testClient, APIReader: testClient, Scheme: testScheme}
}

func tenantCondition(tenant *platformv1alpha1.Tenant, conditionType string) *metav1.Condition {
	for index := range tenant.Status.Conditions {
		if tenant.Status.Conditions[index].Type == conditionType {
			return &tenant.Status.Conditions[index]
		}
	}
	return nil
}

var _ = Describe("Tenant controller", func() {
	Context("direct reconciliation", func() {
		It("creates the derived Namespace without mutating the Tenant", func() {
			tenant := tenantForTest("payments-production")
			reconciler := fakeReconciler(tenant)

			before := &platformv1alpha1.Tenant{}
			key := types.NamespacedName{Name: tenant.Name}
			Expect(reconciler.Get(ctx, key, before)).To(Succeed())

			result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(Equal(ctrl.Result{}))

			after := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, key, after)).To(Succeed())
			Expect(after.Spec).To(Equal(before.Spec))
			Expect(after.Status.ObservedGeneration).To(Equal(after.Generation))
			Expect(after.Status.Phase).To(Equal(platformv1alpha1.TenantPhaseReady))
			Expect(after.Status.Namespace).To(Equal(tenant.Name))
			Expect(after.Status.Conditions).To(HaveLen(5))
			for _, conditionType := range conditionOrder {
				condition := tenantCondition(after, conditionType)
				Expect(condition).NotTo(BeNil())
				Expect(condition.Status).To(Equal(metav1.ConditionTrue))
				Expect(condition.ObservedGeneration).To(Equal(after.Generation))
			}
			Expect(after.Annotations).To(Equal(before.Annotations))
			Expect(after.Finalizers).To(Equal(before.Finalizers))
			statusVersion := after.ResourceVersion
			readyTransition := tenantCondition(after, platformv1alpha1.ConditionReady).LastTransitionTime

			namespace := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, key, namespace)).To(Succeed())
			Expect(namespace.Labels).To(HaveKeyWithValue(managedByLabel, managedByValue))
			Expect(namespace.Labels).To(HaveKeyWithValue(tenantNameLabel, tenant.Name))
			Expect(namespace.Labels).To(HaveKeyWithValue(tenantTeamLabel, "payments"))
			Expect(namespace.Labels).To(HaveKeyWithValue(tenantEnvLabel, "production"))
			for label, value := range platformsecurity.TenantPodSecurityPolicy.Labels() {
				Expect(namespace.Labels).To(HaveKeyWithValue(label, value))
			}
			Expect(namespace.Annotations).To(HaveKeyWithValue(tenantUIDAnnot, string(tenant.UID)))
			Expect(namespace.OwnerReferences).To(BeEmpty())
			quota := &corev1.ResourceQuota{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, quota)).To(Succeed())
			Expect(quota.OwnerReferences).To(BeEmpty())
			limits := &corev1.LimitRange{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: tenant.Name}, limits)).To(Succeed())
			Expect(limits.OwnerReferences).To(BeEmpty())
			role := &rbacv1.Role{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: tenant.Name}, role)).To(Succeed())
			binding := &rbacv1.RoleBinding{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: tenant.Name}, binding)).To(Succeed())
			Expect(binding.Subjects).To(Equal([]rbacv1.Subject{{Kind: rbacv1.GroupKind, APIGroup: rbacv1.GroupName, Name: "tenant-platform:team:payments"}}))
			policies := &networkingv1.NetworkPolicyList{}
			Expect(reconciler.List(ctx, policies, client.InNamespace(tenant.Name))).To(Succeed())
			Expect(policies.Items).To(HaveLen(4))
			policyVersions := map[string]string{}
			for _, policy := range policies.Items {
				policyVersions[policy.Name] = policy.ResourceVersion
			}

			namespaceVersion := namespace.ResourceVersion
			quotaVersion := quota.ResourceVersion
			limitsVersion := limits.ResourceVersion
			roleVersion := role.ResourceVersion
			bindingVersion := binding.ResourceVersion
			writeCounter := &writeCountingClient{Client: reconciler.Client}
			reconciler.Client = writeCounter
			for range 10 {
				result, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
				Expect(err).NotTo(HaveOccurred())
				Expect(result).To(Equal(ctrl.Result{}))
			}
			Expect(writeCounter.totalWrites()).To(BeZero())
			unchanged := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, key, unchanged)).To(Succeed())
			Expect(unchanged.ResourceVersion).To(Equal(namespaceVersion))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, quota)).To(Succeed())
			Expect(quota.ResourceVersion).To(Equal(quotaVersion))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: tenant.Name}, limits)).To(Succeed())
			Expect(limits.ResourceVersion).To(Equal(limitsVersion))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: tenant.Name}, role)).To(Succeed())
			Expect(role.ResourceVersion).To(Equal(roleVersion))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: tenant.Name}, binding)).To(Succeed())
			Expect(binding.ResourceVersion).To(Equal(bindingVersion))
			Expect(reconciler.List(ctx, policies, client.InNamespace(tenant.Name))).To(Succeed())
			for _, policy := range policies.Items {
				Expect(policy.ResourceVersion).To(Equal(policyVersions[policy.Name]))
			}
			Expect(reconciler.Get(ctx, key, after)).To(Succeed())
			Expect(after.ResourceVersion).To(Equal(statusVersion))
			Expect(tenantCondition(after, platformv1alpha1.ConditionReady).LastTransitionTime).To(Equal(readyTransition))
		})

		It("repairs descriptive and security metadata while preserving unrelated metadata", func() {
			tenant := tenantForTest("metadata-production")
			tenant.UID = types.UID("uid-" + tenant.Name)
			namespace := desiredNamespace(tenant)
			namespace.Labels[tenantTeamLabel] = "wrong-team"
			namespace.Labels[platformsecurity.PodSecurityEnforceLabel] = "privileged"
			namespace.Labels[platformsecurity.PodSecurityEnforceVersionLabel] = "latest"
			delete(namespace.Labels, platformsecurity.PodSecurityAuditLabel)
			namespace.Labels[platformsecurity.PodSecurityAuditVersionLabel] = "v1.34"
			delete(namespace.Labels, platformsecurity.PodSecurityWarnLabel)
			namespace.Labels[platformsecurity.PodSecurityWarnVersionLabel] = "v1.34"
			namespace.Labels["example.com/custom"] = "keep-me"
			namespace.Annotations["example.com/note"] = "keep-me-too"
			reconciler := fakeReconciler(tenant, namespace)

			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).NotTo(HaveOccurred())
			after := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, after)).To(Succeed())
			Expect(after.Labels).To(HaveKeyWithValue(tenantTeamLabel, "payments"))
			for label, value := range platformsecurity.TenantPodSecurityPolicy.Labels() {
				Expect(after.Labels).To(HaveKeyWithValue(label, value))
			}
			Expect(after.Labels).To(HaveKeyWithValue("example.com/custom", "keep-me"))
			Expect(after.Annotations).To(HaveKeyWithValue("example.com/note", "keep-me-too"))
		})

		It("rejects an unmanaged Namespace without adopting it", func() {
			tenant := tenantForTest("conflict-production")
			tenant.UID = types.UID("uid-" + tenant.Name)
			namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: tenant.Name}}
			reconciler := fakeReconciler(tenant, namespace)

			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("ownership conflict")))
			after := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, after)).To(Succeed())
			Expect(after.Labels).To(BeEmpty())
			Expect(after.Annotations).To(BeEmpty())
			current := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, current)).To(Succeed())
			Expect(current.Status.Phase).To(Equal(platformv1alpha1.TenantPhaseDegraded))
			Expect(current.Status.Namespace).To(BeEmpty())
			Expect(tenantCondition(current, platformv1alpha1.ConditionNamespaceReady).Status).To(Equal(metav1.ConditionFalse))
			for _, conditionType := range []string{platformv1alpha1.ConditionCapacityReady, platformv1alpha1.ConditionAccessReady, platformv1alpha1.ConditionNetworkReady} {
				Expect(tenantCondition(current, conditionType).Status).To(Equal(metav1.ConditionUnknown))
			}
			Expect(tenantCondition(current, platformv1alpha1.ConditionReady).Status).To(Equal(metav1.ConditionFalse))
		})

		It("rejects a Namespace owned by a different Tenant UID", func() {
			tenant := tenantForTest("reused-production")
			tenant.UID = types.UID("uid-" + tenant.Name)
			namespace := desiredNamespace(tenant)
			namespace.Annotations[tenantUIDAnnot] = "different-uid"
			reconciler := fakeReconciler(tenant, namespace)

			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("ownership conflict")))
			after := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, after)).To(Succeed())
			Expect(after.Annotations).To(HaveKeyWithValue(tenantUIDAnnot, "different-uid"))
		})

		It("does not interfere with a terminating managed Namespace", func() {
			tenant := tenantForTest("terminating-production")
			tenant.UID = types.UID("uid-" + tenant.Name)
			namespace := desiredNamespace(tenant)
			now := metav1.Now()
			namespace.DeletionTimestamp = &now
			namespace.Finalizers = []string{"kubernetes"}
			reconciler := fakeReconciler(tenant, namespace)

			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("is terminating")))
			after := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, after)).To(Succeed())
			Expect(after.Finalizers).To(Equal([]string{"kubernetes"}))
		})

		It("maps only marked Namespaces back to cluster-scoped Tenant requests", func() {
			managed := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Labels: map[string]string{
				managedByLabel: managedByValue, tenantNameLabel: "payments-production",
			}}}
			Expect(requestsForManagedObject(ctx, managed)).To(Equal([]ctrl.Request{{
				NamespacedName: types.NamespacedName{Name: "payments-production"},
			}}))
			Expect(requestsForManagedObject(ctx, &corev1.Namespace{})).To(BeEmpty())
		})

		It("treats a missing Tenant as a successful deletion race", func() {
			orphan := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "does-not-exist"}}
			reconciler := fakeReconciler(orphan)
			result, err := reconciler.Reconcile(ctx, ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "does-not-exist"},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(Equal(ctrl.Result{}))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: orphan.Name}, &corev1.Namespace{})).To(Succeed())
		})

		It("returns unexpected client failures", func() {
			wantErr := errors.New("API unavailable")
			reconciler := &TenantReconciler{Client: failingGetClient{err: wantErr}}
			result, err := reconciler.Reconcile(ctx, ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "payments-production"},
			})
			Expect(err).To(MatchError(wantErr))
			Expect(result).To(Equal(ctrl.Result{}))
		})
	})

	Context("capacity policy reconciliation", func() {
		It("creates quota and limit defaults for every supported profile", func() {
			for _, resourceProfile := range []platformv1alpha1.ResourceProfile{
				platformv1alpha1.ResourceProfileSmall,
				platformv1alpha1.ResourceProfileMedium,
				platformv1alpha1.ResourceProfileLarge,
			} {
				tenant := tenantForTest("profile-" + string(resourceProfile))
				tenant.Spec.ResourceProfile = resourceProfile
				reconciler := fakeReconciler(tenant)
				_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}})
				Expect(err).NotTo(HaveOccurred())

				want, err := profile.ResolveResourcePolicy(resourceProfile)
				Expect(err).NotTo(HaveOccurred())
				quota := &corev1.ResourceQuota{}
				Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, quota)).To(Succeed())
				Expect(apiequality.Semantic.DeepEqual(quota.Spec.Hard, want.Quota)).To(BeTrue())
				limits := &corev1.LimitRange{}
				Expect(reconciler.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: tenant.Name}, limits)).To(Succeed())
				Expect(apiequality.Semantic.DeepEqual(limits.Spec.Limits, desiredLimitItems(want))).To(BeTrue())
			}
		})

		It("updates the same capacity objects when the profile changes", func() {
			tenant := tenantForTest("resize-production")
			tenant.Spec.ResourceProfile = platformv1alpha1.ResourceProfileSmall
			reconciler := fakeReconciler(tenant)
			key := client.ObjectKey{Name: tenant.Name}
			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())

			currentTenant := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, key, currentTenant)).To(Succeed())
			currentTenant.Spec.ResourceProfile = platformv1alpha1.ResourceProfileMedium
			Expect(reconciler.Update(ctx, currentTenant)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())

			want, err := profile.ResolveResourcePolicy(platformv1alpha1.ResourceProfileMedium)
			Expect(err).NotTo(HaveOccurred())
			quota := &corev1.ResourceQuota{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, quota)).To(Succeed())
			Expect(apiequality.Semantic.DeepEqual(quota.Spec.Hard, want.Quota)).To(BeTrue())
			limits := &corev1.LimitRange{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: tenant.Name}, limits)).To(Succeed())
			Expect(apiequality.Semantic.DeepEqual(limits.Spec.Limits, desiredLimitItems(want))).To(BeTrue())
		})

		It("repairs capacity drift and preserves third-party metadata", func() {
			tenant := tenantForTest("capacity-drift")
			reconciler := fakeReconciler(tenant)
			request := ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())

			quota := &corev1.ResourceQuota{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, quota)).To(Succeed())
			quota.Spec.Hard[corev1.ResourceRequestsCPU] = resource.MustParse("100")
			quota.Labels[tenantTeamLabel] = "wrong-team"
			quota.Labels["example.com/custom"] = "keep-me"
			quota.Annotations["example.com/note"] = "keep-me-too"
			Expect(reconciler.Update(ctx, quota)).To(Succeed())

			limits := &corev1.LimitRange{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: tenant.Name}, limits)).To(Succeed())
			limits.Spec.Limits[0].Default[corev1.ResourceCPU] = resource.MustParse("99")
			limits.Labels["example.com/custom"] = "keep-me"
			Expect(reconciler.Update(ctx, limits)).To(Succeed())

			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			want, err := profile.ResolveResourcePolicy(tenant.Spec.ResourceProfile)
			Expect(err).NotTo(HaveOccurred())
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, quota)).To(Succeed())
			Expect(apiequality.Semantic.DeepEqual(quota.Spec.Hard, want.Quota)).To(BeTrue())
			Expect(quota.Labels).To(HaveKeyWithValue(tenantTeamLabel, "payments"))
			Expect(quota.Labels).To(HaveKeyWithValue("example.com/custom", "keep-me"))
			Expect(quota.Annotations).To(HaveKeyWithValue("example.com/note", "keep-me-too"))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: tenant.Name}, limits)).To(Succeed())
			Expect(apiequality.Semantic.DeepEqual(limits.Spec.Limits, desiredLimitItems(want))).To(BeTrue())
			Expect(limits.Labels).To(HaveKeyWithValue("example.com/custom", "keep-me"))
		})

		It("rejects unmanaged capacity objects and mismatched Tenant UIDs", func() {
			tenant := tenantForTest("quota-conflict")
			tenant.UID = types.UID("uid-" + tenant.Name)
			unmanagedQuota := &corev1.ResourceQuota{ObjectMeta: metav1.ObjectMeta{Name: resourceQuotaName, Namespace: tenant.Name}}
			reconciler := fakeReconciler(tenant, desiredNamespace(tenant), unmanagedQuota)
			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("ResourceQuota")))
			Expect(unmanagedQuota.Labels).To(BeEmpty())

			limitTenant := tenantForTest("limit-conflict")
			limitTenant.UID = types.UID("uid-" + limitTenant.Name)
			policy, err := profile.ResolveResourcePolicy(limitTenant.Spec.ResourceProfile)
			Expect(err).NotTo(HaveOccurred())
			unmanagedLimits := &corev1.LimitRange{ObjectMeta: metav1.ObjectMeta{Name: limitRangeName, Namespace: limitTenant.Name}}
			reconciler = fakeReconciler(limitTenant, desiredNamespace(limitTenant), desiredResourceQuota(limitTenant, policy), unmanagedLimits)
			_, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: limitTenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("LimitRange")))
			Expect(unmanagedLimits.Labels).To(BeEmpty())

			uidTenant := tenantForTest("uid-conflict")
			uidTenant.UID = types.UID("uid-" + uidTenant.Name)
			policy, err = profile.ResolveResourcePolicy(uidTenant.Spec.ResourceProfile)
			Expect(err).NotTo(HaveOccurred())
			wrongUIDQuota := desiredResourceQuota(uidTenant, policy)
			wrongUIDQuota.Annotations[tenantUIDAnnot] = "different-uid"
			reconciler = fakeReconciler(uidTenant, desiredNamespace(uidTenant), wrongUIDQuota)
			_, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: uidTenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("ownership conflict")))
			Expect(wrongUIDQuota.Annotations).To(HaveKeyWithValue(tenantUIDAnnot, "different-uid"))
		})
	})

	Context("team access reconciliation", func() {
		It("updates and downsizes Role rules while keeping the Group binding stable", func() {
			tenant := tenantForTest("access-profile")
			tenant.Spec.AccessProfile = platformv1alpha1.AccessProfileReadOnly
			reconciler := fakeReconciler(tenant)
			request := ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())

			binding := &rbacv1.RoleBinding{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: tenant.Name}, binding)).To(Succeed())
			bindingVersion := binding.ResourceVersion
			Expect(binding.Subjects).To(Equal(desiredRoleBinding(tenant).Subjects))

			current := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, current)).To(Succeed())
			current.Spec.AccessProfile = platformv1alpha1.AccessProfileElevatedOperations
			Expect(reconciler.Update(ctx, current)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			elevated, _ := profile.ResolveAccessPolicy(platformv1alpha1.AccessProfileElevatedOperations)
			role := &rbacv1.Role{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: tenant.Name}, role)).To(Succeed())
			Expect(apiequality.Semantic.DeepEqual(role.Rules, elevated.Rules)).To(BeTrue())

			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, current)).To(Succeed())
			current.Spec.AccessProfile = platformv1alpha1.AccessProfileReadOnly
			Expect(reconciler.Update(ctx, current)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			readOnly, _ := profile.ResolveAccessPolicy(platformv1alpha1.AccessProfileReadOnly)
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: tenant.Name}, role)).To(Succeed())
			Expect(apiequality.Semantic.DeepEqual(role.Rules, readOnly.Rules)).To(BeTrue())
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: tenant.Name}, binding)).To(Succeed())
			Expect(binding.ResourceVersion).To(Equal(bindingVersion))
		})

		It("repairs Role and subject drift while preserving metadata", func() {
			tenant := tenantForTest("access-drift")
			reconciler := fakeReconciler(tenant)
			request := ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			role := &rbacv1.Role{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: tenant.Name}, role)).To(Succeed())
			role.Rules = append(role.Rules, rbacv1.PolicyRule{APIGroups: []string{""}, Resources: []string{"secrets"}, Verbs: []string{"*"}})
			role.Labels["example.com/custom"] = "keep-me"
			Expect(reconciler.Update(ctx, role)).To(Succeed())
			binding := &rbacv1.RoleBinding{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: tenant.Name}, binding)).To(Succeed())
			binding.Subjects = []rbacv1.Subject{{Kind: rbacv1.UserKind, Name: "someone"}}
			binding.Annotations["example.com/note"] = "keep-me"
			Expect(reconciler.Update(ctx, binding)).To(Succeed())

			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			policy, _ := profile.ResolveAccessPolicy(tenant.Spec.AccessProfile)
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: tenant.Name}, role)).To(Succeed())
			Expect(apiequality.Semantic.DeepEqual(role.Rules, policy.Rules)).To(BeTrue())
			Expect(role.Labels).To(HaveKeyWithValue("example.com/custom", "keep-me"))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: tenant.Name}, binding)).To(Succeed())
			Expect(binding.Subjects).To(Equal(desiredRoleBinding(tenant).Subjects))
			Expect(binding.Annotations).To(HaveKeyWithValue("example.com/note", "keep-me"))
		})

		It("rejects unmanaged RBAC and immutable roleRef conflicts", func() {
			tenant := tenantForTest("role-conflict")
			tenant.UID = types.UID("uid-" + tenant.Name)
			capacity, _ := profile.ResolveResourcePolicy(tenant.Spec.ResourceProfile)
			unmanagedRole := &rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: tenantRoleName, Namespace: tenant.Name}}
			reconciler := fakeReconciler(tenant, desiredNamespace(tenant), desiredResourceQuota(tenant, capacity), desiredLimitRange(tenant, capacity), unmanagedRole)
			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("Role")))

			bindingTenant := tenantForTest("binding-conflict")
			bindingTenant.UID = types.UID("uid-" + bindingTenant.Name)
			capacity, _ = profile.ResolveResourcePolicy(bindingTenant.Spec.ResourceProfile)
			access, _ := profile.ResolveAccessPolicy(bindingTenant.Spec.AccessProfile)
			wrongRef := desiredRoleBinding(bindingTenant)
			wrongRef.RoleRef.Name = "other-role"
			reconciler = fakeReconciler(bindingTenant, desiredNamespace(bindingTenant), desiredResourceQuota(bindingTenant, capacity), desiredLimitRange(bindingTenant, capacity), desiredRole(bindingTenant, access), wrongRef)
			_, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: bindingTenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("roleRef conflicts")))
		})
	})

	Context("network isolation reconciliation", func() {
		It("creates the fixed policy set and removes connectivity when downsized", func() {
			tenant := tenantForTest("network-profile")
			tenant.Spec.NetworkProfile = platformv1alpha1.NetworkProfileRestricted
			reconciler := fakeReconciler(tenant)
			request := ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			policies := &networkingv1.NetworkPolicyList{}
			Expect(reconciler.List(ctx, policies, client.InNamespace(tenant.Name))).To(Succeed())
			Expect(policies.Items).To(HaveLen(4))

			current := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, current)).To(Succeed())
			current.Spec.NetworkProfile = platformv1alpha1.NetworkProfilePublicAPI
			Expect(reconciler.Update(ctx, current)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			connectivity := &networkingv1.NetworkPolicy{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: connectivityName, Namespace: tenant.Name}, connectivity)).To(Succeed())
			Expect(connectivity.Spec.Ingress).To(HaveLen(2))
			Expect(connectivity.Spec.Egress).To(HaveLen(1))

			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, current)).To(Succeed())
			current.Spec.NetworkProfile = platformv1alpha1.NetworkProfileRestricted
			Expect(reconciler.Update(ctx, current)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: connectivityName, Namespace: tenant.Name}, connectivity)).To(Succeed())
			Expect(connectivity.Spec.Ingress).To(BeEmpty())
			Expect(connectivity.Spec.Egress).To(BeEmpty())
		})

		It("repairs policy drift while preserving metadata", func() {
			tenant := tenantForTest("network-drift")
			reconciler := fakeReconciler(tenant)
			request := ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			deny := &networkingv1.NetworkPolicy{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: defaultDenyName, Namespace: tenant.Name}, deny)).To(Succeed())
			deny.Spec.Ingress = []networkingv1.NetworkPolicyIngressRule{{}}
			deny.Labels["example.com/custom"] = "keep-me"
			Expect(reconciler.Update(ctx, deny)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: defaultDenyName, Namespace: tenant.Name}, deny)).To(Succeed())
			Expect(deny.Spec.Ingress).To(BeEmpty())
			Expect(deny.Labels).To(HaveKeyWithValue("example.com/custom", "keep-me"))
		})

		It("rejects unmanaged and wrong-UID NetworkPolicies", func() {
			tenant := tenantForTest("network-conflict")
			tenant.UID = types.UID("uid-" + tenant.Name)
			capacity, _ := profile.ResolveResourcePolicy(tenant.Spec.ResourceProfile)
			access, _ := profile.ResolveAccessPolicy(tenant.Spec.AccessProfile)
			unmanaged := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: defaultDenyName, Namespace: tenant.Name}}
			reconciler := fakeReconciler(tenant, desiredNamespace(tenant), desiredResourceQuota(tenant, capacity), desiredLimitRange(tenant, capacity), desiredRole(tenant, access), desiredRoleBinding(tenant), unmanaged)
			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("NetworkPolicy")))

			policySet, _ := profile.ResolveNetworkPolicy(tenant.Spec.NetworkProfile, tenant.Spec.Owner.Team, tenant.Spec.Environment)
			wrongUID := desiredNetworkPolicies(tenant, policySet)[0]
			wrongUID.Annotations[tenantUIDAnnot] = "different-uid"
			reconciler = fakeReconciler(tenant, desiredNamespace(tenant), desiredResourceQuota(tenant, capacity), desiredLimitRange(tenant, capacity), desiredRole(tenant, access), desiredRoleBinding(tenant), wrongUID)
			_, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("ownership conflict")))
		})
	})

	Context("reconciliation hardening", func() {
		It("classifies owned, unmanaged, and conflicting resources consistently", func() {
			tenant := tenantForTest("ownership-contract")
			tenant.UID = types.UID("tenant-uid")
			owned := desiredNamespace(tenant)
			Expect(classifyManagedObjectOwnership(owned, tenant)).To(Equal(ownershipOwned))
			Expect(classifyManagedObjectOwnership(&corev1.Namespace{}, tenant)).To(Equal(ownershipUnmanaged))
			owned.Annotations[tenantUIDAnnot] = "different-uid"
			Expect(classifyManagedObjectOwnership(owned, tenant)).To(Equal(ownershipConflict))
		})

		It("handles a create race only after refetching and validating ownership", func() {
			for _, managed := range []bool{true, false} {
				tenant := tenantForTest(fmt.Sprintf("create-race-%t", managed))
				tenant.UID = types.UID("uid-" + tenant.Name)
				capacity, _ := profile.ResolveResourcePolicy(tenant.Spec.ResourceProfile)
				quota := desiredResourceQuota(tenant, capacity)
				if !managed {
					quota.Labels = nil
					quota.Annotations = nil
				}
				reconciler := fakeReconciler(tenant, desiredNamespace(tenant), quota)
				raceClient := &createRaceClient{Client: reconciler.Client, key: client.ObjectKeyFromObject(quota)}
				reconciler.Client = raceClient
				_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: tenant.Name}})
				if managed {
					Expect(err).NotTo(HaveOccurred())
				} else {
					Expect(err).To(MatchError(ContainSubstring("ownership conflict")))
				}
			}
		})

		It("uses fresh reads and UID preconditions for destructive decisions", func() {
			tenant := tenantForTest("strong-read-delete")
			tenant.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicyDelete
			reconciler := fakeReconciler(tenant)
			key := client.ObjectKey{Name: tenant.Name}
			request := ctrl.Request{NamespacedName: key}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			current := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, key, current)).To(Succeed())
			if current.Annotations == nil {
				current.Annotations = map[string]string{}
			}
			current.Annotations[lifecycle.DeletionApprovalUIDAnnotation] = string(current.UID)
			Expect(reconciler.Update(ctx, current)).To(Succeed())
			Expect(reconciler.Delete(ctx, current)).To(Succeed())
			freshReader := &countingReader{Reader: reconciler.Client}
			recorder := &recordingDeleteClient{Client: reconciler.Client}
			reconciler.APIReader = freshReader
			reconciler.Client = recorder
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(freshReader.gets).To(Equal(9))

			object := &corev1.ConfigMap{ObjectMeta: metav1.ObjectMeta{Name: "uid-precondition", Namespace: tenant.Name, UID: types.UID("object-uid")}}
			Expect(recorder.Client.Create(ctx, object)).To(Succeed())
			Expect(reconciler.deleteExactObject(ctx, object)).To(Succeed())
			Expect(recorder.preconditions).NotTo(BeEmpty())
			precondition := recorder.preconditions[len(recorder.preconditions)-1]
			Expect(precondition).NotTo(BeNil())
			Expect(*precondition.UID).To(Equal(types.UID("object-uid")))
		})
	})

	Context("Tenant status contract", func() {
		It("reports dependency-aware capability failures", func() {
			capacityTenant := tenantForTest("status-capacity")
			capacityTenant.UID = types.UID("uid-" + capacityTenant.Name)
			capacityClient := fakeReconciler(capacityTenant, desiredNamespace(capacityTenant),
				&corev1.ResourceQuota{ObjectMeta: metav1.ObjectMeta{Name: resourceQuotaName, Namespace: capacityTenant.Name}})
			_, err := capacityClient.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: capacityTenant.Name}})
			Expect(err).To(HaveOccurred())
			current := &platformv1alpha1.Tenant{}
			Expect(capacityClient.Get(ctx, client.ObjectKey{Name: capacityTenant.Name}, current)).To(Succeed())
			Expect(current.Status.Namespace).To(Equal(capacityTenant.Name))
			Expect(tenantCondition(current, platformv1alpha1.ConditionNamespaceReady).Status).To(Equal(metav1.ConditionTrue))
			Expect(tenantCondition(current, platformv1alpha1.ConditionCapacityReady).Status).To(Equal(metav1.ConditionFalse))
			Expect(tenantCondition(current, platformv1alpha1.ConditionCapacityReady).Reason).To(Equal(reasonOwnershipConflict))
			Expect(tenantCondition(current, platformv1alpha1.ConditionAccessReady).Status).To(Equal(metav1.ConditionUnknown))
			Expect(tenantCondition(current, platformv1alpha1.ConditionNetworkReady).Status).To(Equal(metav1.ConditionUnknown))

			accessTenant := tenantForTest("status-access")
			accessTenant.UID = types.UID("uid-" + accessTenant.Name)
			capacity, _ := profile.ResolveResourcePolicy(accessTenant.Spec.ResourceProfile)
			accessClient := fakeReconciler(accessTenant, desiredNamespace(accessTenant), desiredResourceQuota(accessTenant, capacity),
				desiredLimitRange(accessTenant, capacity), &rbacv1.Role{ObjectMeta: metav1.ObjectMeta{Name: tenantRoleName, Namespace: accessTenant.Name}})
			_, err = accessClient.Reconcile(ctx, ctrl.Request{NamespacedName: client.ObjectKey{Name: accessTenant.Name}})
			Expect(err).To(HaveOccurred())
			Expect(accessClient.Get(ctx, client.ObjectKey{Name: accessTenant.Name}, current)).To(Succeed())
			Expect(tenantCondition(current, platformv1alpha1.ConditionCapacityReady).Status).To(Equal(metav1.ConditionTrue))
			Expect(tenantCondition(current, platformv1alpha1.ConditionAccessReady).Status).To(Equal(metav1.ConditionFalse))
			Expect(tenantCondition(current, platformv1alpha1.ConditionNetworkReady).Status).To(Equal(metav1.ConditionUnknown))

			networkTenant := tenantForTest("status-network")
			networkTenant.UID = types.UID("uid-" + networkTenant.Name)
			capacity, _ = profile.ResolveResourcePolicy(networkTenant.Spec.ResourceProfile)
			access, _ := profile.ResolveAccessPolicy(networkTenant.Spec.AccessProfile)
			conflict := &networkingv1.NetworkPolicy{ObjectMeta: metav1.ObjectMeta{Name: defaultDenyName, Namespace: networkTenant.Name}}
			networkClient := fakeReconciler(networkTenant, desiredNamespace(networkTenant), desiredResourceQuota(networkTenant, capacity),
				desiredLimitRange(networkTenant, capacity), desiredRole(networkTenant, access), desiredRoleBinding(networkTenant), conflict)
			request := ctrl.Request{NamespacedName: client.ObjectKey{Name: networkTenant.Name}}
			_, err = networkClient.Reconcile(ctx, request)
			Expect(err).To(HaveOccurred())
			Expect(networkClient.Get(ctx, client.ObjectKey{Name: networkTenant.Name}, current)).To(Succeed())
			Expect(current.Status.Phase).To(Equal(platformv1alpha1.TenantPhaseDegraded))
			Expect(tenantCondition(current, platformv1alpha1.ConditionAccessReady).Status).To(Equal(metav1.ConditionTrue))
			Expect(tenantCondition(current, platformv1alpha1.ConditionNetworkReady).Status).To(Equal(metav1.ConditionFalse))
			failedTransition := tenantCondition(current, platformv1alpha1.ConditionNetworkReady).LastTransitionTime

			Expect(networkClient.Delete(ctx, conflict)).To(Succeed())
			_, err = networkClient.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(networkClient.Get(ctx, client.ObjectKey{Name: networkTenant.Name}, current)).To(Succeed())
			Expect(current.Status.Phase).To(Equal(platformv1alpha1.TenantPhaseReady))
			Expect(tenantCondition(current, platformv1alpha1.ConditionNetworkReady).Status).To(Equal(metav1.ConditionTrue))
			Expect(tenantCondition(current, platformv1alpha1.ConditionNetworkReady).LastTransitionTime).NotTo(Equal(failedTransition))
			Expect(tenantCondition(current, platformv1alpha1.ConditionReady).Status).To(Equal(metav1.ConditionTrue))
		})

		It("advances observed generations without mutating spec", func() {
			tenant := tenantForTest("status-generation")
			tenant.Generation = 2
			originalSpec := tenant.Spec
			reconciler := fakeReconciler(tenant)
			key := client.ObjectKey{Name: tenant.Name}
			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
			current := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, key, current)).To(Succeed())
			Expect(current.Status.ObservedGeneration).To(Equal(int64(2)))
			current.Spec.ResourceProfile = platformv1alpha1.ResourceProfileLarge
			current.Generation = 3
			Expect(reconciler.Update(ctx, current)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
			Expect(err).NotTo(HaveOccurred())
			Expect(reconciler.Get(ctx, key, current)).To(Succeed())
			Expect(current.Status.ObservedGeneration).To(Equal(int64(3)))
			for _, condition := range current.Status.Conditions {
				Expect(condition.ObservedGeneration).To(Equal(int64(3)))
			}
			originalSpec.ResourceProfile = platformv1alpha1.ResourceProfileLarge
			Expect(current.Spec).To(Equal(originalSpec))
		})
	})

	Context("guarded deletion lifecycle", func() {
		It("installs one finalizer and retains resources by default", func() {
			tenant := tenantForTest("retain-production")
			reconciler := fakeReconciler(tenant)
			key := client.ObjectKey{Name: tenant.Name}
			request := ctrl.Request{NamespacedName: key}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			current := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, key, current)).To(Succeed())
			Expect(current.Finalizers).To(Equal([]string{tenantFinalizer}))
			version := current.ResourceVersion
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(reconciler.Get(ctx, key, current)).To(Succeed())
			Expect(current.ResourceVersion).To(Equal(version))

			Expect(reconciler.Delete(ctx, current)).To(Succeed())
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(apierrors.IsNotFound(reconciler.Get(ctx, key, &platformv1alpha1.Tenant{}))).To(BeTrue())
			Expect(reconciler.Get(ctx, key, &corev1.Namespace{})).To(Succeed())
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, &corev1.ResourceQuota{})).To(Succeed())
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: tenant.Name}, &rbacv1.Role{})).To(Succeed())
			policies := &networkingv1.NetworkPolicyList{}
			Expect(reconciler.List(ctx, policies, client.InNamespace(tenant.Name))).To(Succeed())
			Expect(policies.Items).To(HaveLen(4))
		})

		It("blocks delete policy without current UID approval", func() {
			for _, approval := range []string{"", "stale-uid"} {
				tenant := tenantForTest("blocked-" + approval + "-production")
				tenant.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicyDelete
				reconciler := fakeReconciler(tenant)
				key := client.ObjectKey{Name: tenant.Name}
				request := ctrl.Request{NamespacedName: key}
				_, err := reconciler.Reconcile(ctx, request)
				Expect(err).NotTo(HaveOccurred())
				current := &platformv1alpha1.Tenant{}
				Expect(reconciler.Get(ctx, key, current)).To(Succeed())
				if approval != "" {
					if current.Annotations == nil {
						current.Annotations = map[string]string{}
					}
					current.Annotations[lifecycle.DeletionApprovalUIDAnnotation] = approval
					Expect(reconciler.Update(ctx, current)).To(Succeed())
				}
				Expect(reconciler.Delete(ctx, current)).To(Succeed())
				_, err = reconciler.Reconcile(ctx, request)
				Expect(err).NotTo(HaveOccurred())
				Expect(reconciler.Get(ctx, key, current)).To(Succeed())
				Expect(current.Status.Phase).To(Equal(platformv1alpha1.TenantPhaseTerminating))
				Expect(tenantCondition(current, platformv1alpha1.ConditionReady).Reason).To(Equal(reasonDeletionApprovalRequired))
				Expect(current.Finalizers).To(ContainElement(tenantFinalizer))
				Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, &corev1.Namespace{})).To(Succeed())
				wantSpec := current.Spec
				writeCounter := &writeCountingClient{Client: reconciler.Client}
				reconciler.Client = writeCounter
				for range 5 {
					_, err = reconciler.Reconcile(ctx, request)
					Expect(err).NotTo(HaveOccurred())
				}
				Expect(writeCounter.totalWrites()).To(BeZero())
				Expect(reconciler.Get(ctx, key, current)).To(Succeed())
				Expect(current.Spec).To(Equal(wantSpec))
			}
		})

		It("preflights every resource and deletes children before the Namespace", func() {
			tenant := tenantForTest("delete-production")
			tenant.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicyDelete
			reconciler := fakeReconciler(tenant)
			key := client.ObjectKey{Name: tenant.Name}
			request := ctrl.Request{NamespacedName: key}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			current := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, key, current)).To(Succeed())
			if current.Annotations == nil {
				current.Annotations = map[string]string{}
			}
			current.Annotations[lifecycle.DeletionApprovalUIDAnnotation] = string(current.UID)
			Expect(reconciler.Update(ctx, current)).To(Succeed())
			baseClient := reconciler.Client
			quotaKey := client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}
			quota := &corev1.ResourceQuota{}
			Expect(baseClient.Get(ctx, quotaKey, quota)).To(Succeed())
			Expect(baseClient.Delete(ctx, quota)).To(Succeed())
			Expect(baseClient.Delete(ctx, current)).To(Succeed())
			recorder := &recordingDeleteClient{Client: baseClient}
			reconciler.Client = recorder

			result, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.RequeueAfter).To(Equal(namespaceDeletionPollInterval))
			Expect(recorder.deleted).To(HaveLen(7))
			Expect(recorder.deleted).NotTo(ContainElement(key))
			Expect(apierrors.IsNotFound(baseClient.Get(ctx, quotaKey, &corev1.ResourceQuota{}))).To(BeTrue())
			result, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(result.RequeueAfter).To(Equal(namespaceDeletionPollInterval))
			Expect(recorder.deleted).To(HaveLen(8))
			Expect(recorder.deleted[7]).To(Equal(key))
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			Expect(apierrors.IsNotFound(reconciler.Get(ctx, key, &platformv1alpha1.Tenant{}))).To(BeTrue())
		})

		It("blocks all deletion when preflight finds one ownership conflict", func() {
			tenant := tenantForTest("preflight-conflict")
			tenant.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicyDelete
			reconciler := fakeReconciler(tenant)
			key := client.ObjectKey{Name: tenant.Name}
			request := ctrl.Request{NamespacedName: key}
			_, err := reconciler.Reconcile(ctx, request)
			Expect(err).NotTo(HaveOccurred())
			policy := &networkingv1.NetworkPolicy{}
			policyKey := client.ObjectKey{Name: connectivityName, Namespace: tenant.Name}
			Expect(reconciler.Get(ctx, policyKey, policy)).To(Succeed())
			policy.Annotations[tenantUIDAnnot] = "wrong-uid"
			Expect(reconciler.Update(ctx, policy)).To(Succeed())
			current := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, key, current)).To(Succeed())
			if current.Annotations == nil {
				current.Annotations = map[string]string{}
			}
			current.Annotations[lifecycle.DeletionApprovalUIDAnnotation] = string(current.UID)
			Expect(reconciler.Update(ctx, current)).To(Succeed())
			baseClient := reconciler.Client
			Expect(baseClient.Delete(ctx, current)).To(Succeed())
			recorder := &recordingDeleteClient{Client: baseClient}
			reconciler.Client = recorder
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).To(MatchError(ContainSubstring("deletion preflight")))
			Expect(recorder.deleted).To(BeEmpty())
			Expect(reconciler.Get(ctx, key, current)).To(Succeed())
			Expect(current.Status.Phase).To(Equal(platformv1alpha1.TenantPhaseTerminating))
			Expect(tenantCondition(current, platformv1alpha1.ConditionReady).Reason).To(Equal(reasonDeletionBlocked))
			writeCounter := &writeCountingClient{Client: recorder.Client}
			reconciler.Client = writeCounter
			_, err = reconciler.Reconcile(ctx, request)
			Expect(err).To(HaveOccurred())
			Expect(writeCounter.totalWrites()).To(BeZero())
		})
	})

	Context("manager integration", Ordered, func() {
		It("creates, repairs, and recreates a Namespace without deleting it with the Tenant", func() {
			mgr, err := ctrl.NewManager(cfg, ctrl.Options{
				Scheme:  testScheme,
				Metrics: metricsserver.Options{BindAddress: "0"},
			})
			Expect(err).NotTo(HaveOccurred())

			name := "manager-watch-production"
			observed := make(chan struct{})
			trackingClient := &observingClient{
				Client:     mgr.GetClient(),
				tenantName: name,
				observed:   observed,
			}
			reconciler := &TenantReconciler{Client: trackingClient, APIReader: mgr.GetAPIReader(), Scheme: mgr.GetScheme()}
			Expect(reconciler.SetupWithManager(mgr)).To(Succeed())

			managerCtx, stopManager := context.WithCancel(ctx)
			DeferCleanup(stopManager)
			go func() {
				defer GinkgoRecover()
				Expect(mgr.Start(managerCtx)).To(Succeed())
			}()
			Expect(mgr.GetCache().WaitForCacheSync(managerCtx)).To(BeTrue())

			tenant := tenantForTest(name)
			Expect(k8sClient.Create(ctx, tenant)).To(Succeed())
			created := tenant.DeepCopy()

			Eventually(observed).Should(BeClosed())

			after := &platformv1alpha1.Tenant{}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name}, after)).To(Succeed())
				g.Expect(after.Status.ObservedGeneration).To(Equal(after.Generation))
				ready := tenantCondition(after, platformv1alpha1.ConditionReady)
				g.Expect(ready).NotTo(BeNil())
				if ready != nil {
					g.Expect(ready.Status).To(Equal(metav1.ConditionTrue))
				}
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(after.Spec).To(Equal(created.Spec))
			Expect(after.Status.Namespace).To(Equal(name))
			Expect(after.Status.Conditions).To(HaveLen(5))
			Expect(after.Annotations).To(Equal(created.Annotations))
			Expect(after.Finalizers).To(Equal(created.Finalizers))

			namespace := &corev1.Namespace{}
			Eventually(func() error {
				return k8sClient.Get(ctx, types.NamespacedName{Name: name}, namespace)
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(namespace.Labels).To(HaveKeyWithValue(tenantTeamLabel, "payments"))
			Expect(namespace.Annotations).To(HaveKeyWithValue(tenantUIDAnnot, string(created.UID)))
			Expect(namespace.OwnerReferences).To(BeEmpty())

			namespace.Labels[tenantTeamLabel] = "wrong-team"
			namespace.Labels["example.com/custom"] = "keep-me"
			Expect(k8sClient.Update(ctx, namespace)).To(Succeed())
			Eventually(func(g Gomega) {
				current := &corev1.Namespace{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, current)).To(Succeed())
				g.Expect(current.Labels).To(HaveKeyWithValue(tenantTeamLabel, "payments"))
				g.Expect(current.Labels).To(HaveKeyWithValue("example.com/custom", "keep-me"))
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())

			oldNamespaceUID := namespace.UID
			Expect(k8sClient.Delete(ctx, namespace)).To(Succeed())
			Eventually(func(g Gomega) {
				recreated := &corev1.Namespace{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, recreated)).To(Succeed())
				g.Expect(recreated.UID).NotTo(Equal(oldNamespaceUID))
				g.Expect(recreated.Annotations).To(HaveKeyWithValue(tenantUIDAnnot, string(created.UID)))
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())

			quota := &corev1.ResourceQuota{}
			limits := &corev1.LimitRange{}
			Eventually(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: name}, quota)
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Eventually(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: name}, limits)
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			role := &rbacv1.Role{}
			binding := &rbacv1.RoleBinding{}
			Eventually(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: name}, role)
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Eventually(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: name}, binding)
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(binding.Subjects).To(Equal(desiredRoleBinding(created).Subjects))

			currentTenant := &platformv1alpha1.Tenant{}
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, currentTenant)).To(Succeed())
			currentTenant.Spec.ResourceProfile = platformv1alpha1.ResourceProfileLarge
			currentTenant.Spec.AccessProfile = platformv1alpha1.AccessProfileElevatedOperations
			Expect(k8sClient.Update(ctx, currentTenant)).To(Succeed())
			largePolicy, err := profile.ResolveResourcePolicy(platformv1alpha1.ResourceProfileLarge)
			Expect(err).NotTo(HaveOccurred())
			Eventually(func(g Gomega) {
				current := &corev1.ResourceQuota{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: name}, current)).To(Succeed())
				g.Expect(apiequality.Semantic.DeepEqual(current.Spec.Hard, largePolicy.Quota)).To(BeTrue())
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			elevatedPolicy, err := profile.ResolveAccessPolicy(platformv1alpha1.AccessProfileElevatedOperations)
			Expect(err).NotTo(HaveOccurred())
			Eventually(func(g Gomega) {
				current := &rbacv1.Role{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: name}, current)).To(Succeed())
				g.Expect(apiequality.Semantic.DeepEqual(current.Rules, elevatedPolicy.Rules)).To(BeTrue())
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())

			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: name}, quota)).To(Succeed())
			quota.Spec.Hard[corev1.ResourceRequestsCPU] = resource.MustParse("100")
			Expect(k8sClient.Update(ctx, quota)).To(Succeed())
			Eventually(func(g Gomega) {
				current := &corev1.ResourceQuota{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: name}, current)).To(Succeed())
				g.Expect(apiequality.Semantic.DeepEqual(current.Spec.Hard, largePolicy.Quota)).To(BeTrue())
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())

			Expect(k8sClient.Delete(ctx, limits)).To(Succeed())
			Eventually(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: name}, &corev1.LimitRange{})
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())

			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: name}, role)).To(Succeed())
			role.Rules = nil
			Expect(k8sClient.Update(ctx, role)).To(Succeed())
			Eventually(func(g Gomega) {
				current := &rbacv1.Role{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: name}, current)).To(Succeed())
				g.Expect(apiequality.Semantic.DeepEqual(current.Rules, elevatedPolicy.Rules)).To(BeTrue())
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(k8sClient.Delete(ctx, binding)).To(Succeed())
			Eventually(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: name}, &rbacv1.RoleBinding{})
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())

			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, currentTenant)).To(Succeed())
			currentTenant.Spec.NetworkProfile = platformv1alpha1.NetworkProfilePublicAPI
			Expect(k8sClient.Update(ctx, currentTenant)).To(Succeed())
			connectivity := &networkingv1.NetworkPolicy{}
			Eventually(func(g Gomega) {
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: connectivityName, Namespace: name}, connectivity)).To(Succeed())
				g.Expect(connectivity.Spec.Ingress).To(HaveLen(2))
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			connectivity.Spec.Ingress = nil
			Expect(k8sClient.Update(ctx, connectivity)).To(Succeed())
			Eventually(func(g Gomega) {
				current := &networkingv1.NetworkPolicy{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: connectivityName, Namespace: name}, current)).To(Succeed())
				g.Expect(current.Spec.Ingress).To(HaveLen(2))
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			dnsPolicy := &networkingv1.NetworkPolicy{}
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: allowDNSName, Namespace: name}, dnsPolicy)).To(Succeed())
			Expect(k8sClient.Delete(ctx, dnsPolicy)).To(Succeed())
			Eventually(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: allowDNSName, Namespace: name}, &networkingv1.NetworkPolicy{})
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, currentTenant)).To(Succeed())
			currentTenant.Spec.NetworkProfile = platformv1alpha1.NetworkProfileRestricted
			Expect(k8sClient.Update(ctx, currentTenant)).To(Succeed())
			Eventually(func(g Gomega) {
				current := &networkingv1.NetworkPolicy{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: connectivityName, Namespace: name}, current)).To(Succeed())
				g.Expect(current.Spec.Ingress).To(BeEmpty())
				g.Expect(current.Spec.Egress).To(BeEmpty())
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Eventually(func(g Gomega) {
				current := &platformv1alpha1.Tenant{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, current)).To(Succeed())
				g.Expect(current.Status.ObservedGeneration).To(Equal(current.Generation))
				ready := tenantCondition(current, platformv1alpha1.ConditionReady)
				g.Expect(ready).NotTo(BeNil())
				if ready != nil {
					g.Expect(ready.ObservedGeneration).To(Equal(current.Generation))
				}
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())

			conflictName := "manager-conflict-production"
			unmanagedNamespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: conflictName}}
			Expect(k8sClient.Create(ctx, unmanagedNamespace)).To(Succeed())
			conflictedTenant := tenantForTest(conflictName)
			Expect(k8sClient.Create(ctx, conflictedTenant)).To(Succeed())
			Eventually(func(g Gomega) {
				current := &platformv1alpha1.Tenant{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: conflictName}, current)).To(Succeed())
				g.Expect(current.Status.ObservedGeneration).To(Equal(current.Generation))
				g.Expect(current.Status.Phase).To(Equal(platformv1alpha1.TenantPhaseDegraded))
				g.Expect(current.Status.Namespace).To(BeEmpty())
				namespaceReady := tenantCondition(current, platformv1alpha1.ConditionNamespaceReady)
				g.Expect(namespaceReady).NotTo(BeNil())
				if namespaceReady != nil {
					g.Expect(namespaceReady.Status).To(Equal(metav1.ConditionFalse))
				}
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(k8sClient.Delete(ctx, unmanagedNamespace)).To(Succeed())
			Eventually(func(g Gomega) {
				current := &platformv1alpha1.Tenant{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: conflictName}, current)).To(Succeed())
				g.Expect(current.Status.Phase).To(Equal(platformv1alpha1.TenantPhaseReady))
				ready := tenantCondition(current, platformv1alpha1.ConditionReady)
				g.Expect(ready).NotTo(BeNil())
				if ready != nil {
					g.Expect(ready.Status).To(Equal(metav1.ConditionTrue))
				}
			}, 30*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: conflictName}, conflictedTenant)).To(Succeed())
			conflictedTenant.Spec.DeletionPolicy = platformv1alpha1.TenantDeletionPolicyDelete
			if conflictedTenant.Annotations == nil {
				conflictedTenant.Annotations = map[string]string{}
			}
			conflictedTenant.Annotations[lifecycle.DeletionApprovalUIDAnnotation] = string(conflictedTenant.UID)
			Expect(k8sClient.Update(ctx, conflictedTenant)).To(Succeed())
			Expect(k8sClient.Delete(ctx, conflictedTenant)).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKey{Name: conflictName}, &platformv1alpha1.Tenant{}))
			}, 30*time.Second, 100*time.Millisecond).Should(BeTrue())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKey{Name: conflictName}, &corev1.Namespace{}))
			}, 30*time.Second, 100*time.Millisecond).Should(BeTrue())

			Expect(k8sClient.Delete(ctx, currentTenant)).To(Succeed())
			Eventually(func() bool {
				return apierrors.IsNotFound(k8sClient.Get(ctx, client.ObjectKey{Name: name}, &platformv1alpha1.Tenant{}))
			}, 30*time.Second, 100*time.Millisecond).Should(BeTrue())
			Consistently(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: name}, &corev1.Namespace{})
			}, 2*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: name}, &corev1.ResourceQuota{})).To(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: name}, &corev1.LimitRange{})).To(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: tenantRoleName, Namespace: name}, &rbacv1.Role{})).To(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: tenantBindingName, Namespace: name}, &rbacv1.RoleBinding{})).To(Succeed())
			remainingPolicies := &networkingv1.NetworkPolicyList{}
			Expect(k8sClient.List(ctx, remainingPolicies, client.InNamespace(name))).To(Succeed())
			Expect(remainingPolicies.Items).To(HaveLen(4))
		})
	})
})
