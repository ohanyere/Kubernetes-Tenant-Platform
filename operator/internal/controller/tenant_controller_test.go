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
	"sync"
	"time"

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	"k8s.io/apimachinery/pkg/api/resource"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/operator/internal/profile"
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
	for _, object := range objects {
		if tenant, ok := object.(*platformv1alpha1.Tenant); ok && tenant.UID == "" {
			tenant.UID = types.UID("uid-" + tenant.Name)
		}
	}
	return &TenantReconciler{
		Client: fake.NewClientBuilder().WithScheme(testScheme).WithObjects(objects...).Build(),
		Scheme: testScheme,
	}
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
			Expect(after.Status).To(Equal(before.Status))
			Expect(after.Annotations).To(Equal(before.Annotations))
			Expect(after.Finalizers).To(Equal(before.Finalizers))
			Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))

			namespace := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, key, namespace)).To(Succeed())
			Expect(namespace.Labels).To(HaveKeyWithValue(managedByLabel, managedByValue))
			Expect(namespace.Labels).To(HaveKeyWithValue(tenantNameLabel, tenant.Name))
			Expect(namespace.Labels).To(HaveKeyWithValue(tenantTeamLabel, "payments"))
			Expect(namespace.Labels).To(HaveKeyWithValue(tenantEnvLabel, "production"))
			Expect(namespace.Annotations).To(HaveKeyWithValue(tenantUIDAnnot, string(tenant.UID)))
			Expect(namespace.OwnerReferences).To(BeEmpty())
			quota := &corev1.ResourceQuota{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, quota)).To(Succeed())
			Expect(quota.OwnerReferences).To(BeEmpty())
			limits := &corev1.LimitRange{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: tenant.Name}, limits)).To(Succeed())
			Expect(limits.OwnerReferences).To(BeEmpty())

			namespaceVersion := namespace.ResourceVersion
			quotaVersion := quota.ResourceVersion
			limitsVersion := limits.ResourceVersion
			for range 10 {
				result, err = reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
				Expect(err).NotTo(HaveOccurred())
				Expect(result).To(Equal(ctrl.Result{}))
			}
			unchanged := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, key, unchanged)).To(Succeed())
			Expect(unchanged.ResourceVersion).To(Equal(namespaceVersion))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: tenant.Name}, quota)).To(Succeed())
			Expect(quota.ResourceVersion).To(Equal(quotaVersion))
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: tenant.Name}, limits)).To(Succeed())
			Expect(limits.ResourceVersion).To(Equal(limitsVersion))
		})

		It("repairs descriptive metadata while preserving unrelated metadata", func() {
			tenant := tenantForTest("metadata-production")
			tenant.UID = types.UID("uid-" + tenant.Name)
			namespace := desiredNamespace(tenant)
			namespace.Labels[tenantTeamLabel] = "wrong-team"
			namespace.Labels["example.com/custom"] = "keep-me"
			namespace.Annotations["example.com/note"] = "keep-me-too"
			reconciler := fakeReconciler(tenant, namespace)

			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).NotTo(HaveOccurred())
			after := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, after)).To(Succeed())
			Expect(after.Labels).To(HaveKeyWithValue(tenantTeamLabel, "payments"))
			Expect(after.Labels).To(HaveKeyWithValue("example.com/custom", "keep-me"))
			Expect(after.Annotations).To(HaveKeyWithValue("example.com/note", "keep-me-too"))
		})

		It("rejects an unmanaged Namespace without adopting it", func() {
			tenant := tenantForTest("conflict-production")
			tenant.UID = types.UID("uid-" + tenant.Name)
			namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: tenant.Name}}
			reconciler := fakeReconciler(tenant, namespace)

			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("ownership conflicts")))
			after := &corev1.Namespace{}
			Expect(reconciler.Get(ctx, client.ObjectKey{Name: tenant.Name}, after)).To(Succeed())
			Expect(after.Labels).To(BeEmpty())
			Expect(after.Annotations).To(BeEmpty())
		})

		It("rejects a Namespace owned by a different Tenant UID", func() {
			tenant := tenantForTest("reused-production")
			tenant.UID = types.UID("uid-" + tenant.Name)
			namespace := desiredNamespace(tenant)
			namespace.Annotations[tenantUIDAnnot] = "different-uid"
			reconciler := fakeReconciler(tenant, namespace)

			_, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: types.NamespacedName{Name: tenant.Name}})
			Expect(err).To(MatchError(ContainSubstring("ownership conflicts")))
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
			Expect(err).To(MatchError(ContainSubstring("ownership conflicts")))
			Expect(wrongUIDQuota.Annotations).To(HaveKeyWithValue(tenantUIDAnnot, "different-uid"))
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
			reconciler := &TenantReconciler{Client: trackingClient, Scheme: mgr.GetScheme()}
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
			Expect(k8sClient.Get(ctx, types.NamespacedName{Name: name}, after)).To(Succeed())
			Expect(after.Spec).To(Equal(created.Spec))
			Expect(after.Status).To(Equal(created.Status))
			Expect(after.Annotations).To(Equal(created.Annotations))
			Expect(after.Finalizers).To(Equal(created.Finalizers))
			Expect(after.ResourceVersion).To(Equal(created.ResourceVersion))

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

			currentTenant := &platformv1alpha1.Tenant{}
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: name}, currentTenant)).To(Succeed())
			currentTenant.Spec.ResourceProfile = platformv1alpha1.ResourceProfileLarge
			Expect(k8sClient.Update(ctx, currentTenant)).To(Succeed())
			largePolicy, err := profile.ResolveResourcePolicy(platformv1alpha1.ResourceProfileLarge)
			Expect(err).NotTo(HaveOccurred())
			Eventually(func(g Gomega) {
				current := &corev1.ResourceQuota{}
				g.Expect(k8sClient.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: name}, current)).To(Succeed())
				g.Expect(apiequality.Semantic.DeepEqual(current.Spec.Hard, largePolicy.Quota)).To(BeTrue())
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

			Expect(k8sClient.Delete(ctx, currentTenant)).To(Succeed())
			Consistently(func() error {
				return k8sClient.Get(ctx, client.ObjectKey{Name: name}, &corev1.Namespace{})
			}, 2*time.Second, 100*time.Millisecond).Should(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: resourceQuotaName, Namespace: name}, &corev1.ResourceQuota{})).To(Succeed())
			Expect(k8sClient.Get(ctx, client.ObjectKey{Name: limitRangeName, Namespace: name}, &corev1.LimitRange{})).To(Succeed())
		})
	})
})
