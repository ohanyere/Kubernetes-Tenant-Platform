// Package metrics defines the Tenant platform's bounded custom metrics.
package metrics

import (
	"github.com/prometheus/client_golang/prometheus"
	ctrlmetrics "sigs.k8s.io/controller-runtime/pkg/metrics"
)

const (
	ReasonOwnershipConflict = "ownership_conflict"
	ReasonAPIError          = "api_error"
	ReasonInvalidProfile    = "invalid_profile"
	ReasonStatusError       = "status_error"
	ReasonDeletionBlocked   = "deletion_blocked"
	ReasonApprovalMissing   = "approval_missing"
	ReasonInvalidPolicy     = "invalid_deletion_policy"
)

var (
	reconcileFailures = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tenant_platform_reconcile_failures_total",
		Help: "Tenant reconciliation failures by bounded component and reason.",
	}, []string{"component", "reason"})
	managedResourceMutations = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tenant_platform_managed_resource_mutations_total",
		Help: "Successful Kubernetes writes initiated by the Tenant controller.",
	}, []string{"resource_kind", "operation"})
	admissionRejections = prometheus.NewCounterVec(prometheus.CounterOpts{
		Name: "tenant_platform_admission_rejections_total",
		Help: "Tenant DELETE admission rejections by bounded reason.",
	}, []string{"reason"})
)

func init() {
	ctrlmetrics.Registry.MustRegister(reconcileFailures, managedResourceMutations, admissionRejections)
}

// ObserveReconcileFailure records one failed component reconciliation.
func ObserveReconcileFailure(component, reason string) {
	reconcileFailures.WithLabelValues(component, reason).Inc()
}

// ObserveManagedResourceMutation records one successful Kubernetes write.
func ObserveManagedResourceMutation(resourceKind, operation string) {
	managedResourceMutations.WithLabelValues(resourceKind, operation).Inc()
}

// ObserveAdmissionRejection records one rejected Tenant DELETE request.
func ObserveAdmissionRejection(reason string) {
	admissionRejections.WithLabelValues(reason).Inc()
}

// Test-only accessors return collectors without exposing metric implementation to domain APIs.
func ReconcileFailuresCollector() *prometheus.CounterVec        { return reconcileFailures }
func ManagedResourceMutationsCollector() *prometheus.CounterVec { return managedResourceMutations }
func AdmissionRejectionsCollector() *prometheus.CounterVec      { return admissionRejections }
