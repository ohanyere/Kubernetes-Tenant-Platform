package controller

import (
	"context"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"
	corev1 "k8s.io/api/core/v1"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client/fake"

	platformmetrics "example.invalid/kubernetes-tenant-platform/operator/internal/metrics"
)

func TestMutationMetricCountsSuccessfulWritesOnly(t *testing.T) {
	scheme := runtime.NewScheme()
	if err := corev1.AddToScheme(scheme); err != nil {
		t.Fatal(err)
	}
	reconciler := &TenantReconciler{Client: fake.NewClientBuilder().WithScheme(scheme).Build()}
	counter := platformmetrics.ManagedResourceMutationsCollector().WithLabelValues("Namespace", "create")
	before := testutil.ToFloat64(counter)
	namespace := &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{Name: "observed"}}
	if err := reconciler.createManaged(context.Background(), namespace); err != nil {
		t.Fatal(err)
	}
	afterSuccess := testutil.ToFloat64(counter)
	if afterSuccess != before+1 {
		t.Fatalf("successful create delta = %v, want 1", afterSuccess-before)
	}
	if err := reconciler.createManaged(context.Background(), namespace.DeepCopy()); err == nil {
		t.Fatal("duplicate create succeeded")
	}
	if afterFailure := testutil.ToFloat64(counter); afterFailure != afterSuccess {
		t.Fatalf("failed create changed counter by %v", afterFailure-afterSuccess)
	}
}

func TestOwnershipFailureMetricUsesBoundedDimensions(t *testing.T) {
	counter := platformmetrics.ReconcileFailuresCollector().WithLabelValues("network", platformmetrics.ReasonOwnershipConflict)
	before := testutil.ToFloat64(counter)
	reconciler := &TenantReconciler{}
	reconciler.observeCapabilityFailure(context.Background(), tenantForTest("observed-conflict"), "network", &ownershipConflictError{
		kind: "NetworkPolicy", name: defaultDenyName, state: ownershipUnmanaged,
	})
	if after := testutil.ToFloat64(counter); after != before+1 {
		t.Fatalf("ownership failure delta = %v, want 1", after-before)
	}
}

func TestConvergedReconciliationDoesNotIncrementMutationMetric(t *testing.T) {
	tenant := tenantForTest("metric-steady-state")
	reconciler := fakeReconciler(tenant)
	request := ctrl.Request{NamespacedName: clientKey(tenant.Name)}
	if _, err := reconciler.Reconcile(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	before := mutationTotal()
	if _, err := reconciler.Reconcile(context.Background(), request); err != nil {
		t.Fatal(err)
	}
	if after := mutationTotal(); after != before {
		t.Fatalf("stable reconciliation mutation delta = %v, want 0", after-before)
	}
}

func mutationTotal() float64 {
	total := 0.0
	for _, kind := range []string{"Namespace", "ResourceQuota", "LimitRange", "Role", "RoleBinding", "NetworkPolicy", "Tenant"} {
		for _, operation := range []string{"create", "patch", "delete"} {
			total += testutil.ToFloat64(platformmetrics.ManagedResourceMutationsCollector().WithLabelValues(kind, operation))
		}
	}
	return total
}

func clientKey(name string) types.NamespacedName { return types.NamespacedName{Name: name} }
