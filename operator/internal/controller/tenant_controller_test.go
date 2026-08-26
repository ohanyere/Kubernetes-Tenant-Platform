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

	. "github.com/onsi/ginkgo/v2"
	. "github.com/onsi/gomega"

	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"
	metricsserver "sigs.k8s.io/controller-runtime/pkg/metrics/server"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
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
	return &TenantReconciler{
		Client: fake.NewClientBuilder().WithScheme(testScheme).WithObjects(objects...).Build(),
		Scheme: testScheme,
	}
}

var _ = Describe("Tenant controller", func() {
	Context("direct reconciliation", func() {
		It("observes an existing cluster-scoped Tenant without mutation or requeue", func() {
			tenant := tenantForTest("payments-production")
			reconciler := fakeReconciler(tenant)

			before := &platformv1alpha1.Tenant{}
			key := types.NamespacedName{Name: tenant.Name}
			Expect(reconciler.Get(ctx, key, before)).To(Succeed())

			for range 10 {
				result, err := reconciler.Reconcile(ctx, ctrl.Request{NamespacedName: key})
				Expect(err).NotTo(HaveOccurred())
				Expect(result).To(Equal(ctrl.Result{}))
			}

			after := &platformv1alpha1.Tenant{}
			Expect(reconciler.Get(ctx, key, after)).To(Succeed())
			Expect(after.Spec).To(Equal(before.Spec))
			Expect(after.Status).To(Equal(before.Status))
			Expect(after.Annotations).To(Equal(before.Annotations))
			Expect(after.Finalizers).To(Equal(before.Finalizers))
			Expect(after.ResourceVersion).To(Equal(before.ResourceVersion))

			tenants := &platformv1alpha1.TenantList{}
			Expect(reconciler.List(ctx, tenants)).To(Succeed())
			Expect(tenants.Items).To(HaveLen(1))
		})

		It("treats a missing Tenant as a successful deletion race", func() {
			reconciler := fakeReconciler()
			result, err := reconciler.Reconcile(ctx, ctrl.Request{
				NamespacedName: types.NamespacedName{Name: "does-not-exist"},
			})
			Expect(err).NotTo(HaveOccurred())
			Expect(result).To(Equal(ctrl.Result{}))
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

	Context("manager integration", Ordered, func() {
		It("registers the Tenant watch and reconciles an API-server event without mutation", func() {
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

			namespacesBefore := &corev1.NamespaceList{}
			Expect(k8sClient.List(ctx, namespacesBefore)).To(Succeed())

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

			namespacesAfter := &corev1.NamespaceList{}
			Expect(k8sClient.List(ctx, namespacesAfter)).To(Succeed())
			Expect(namespacesAfter.Items).To(HaveLen(len(namespacesBefore.Items)))
		})
	})
})
