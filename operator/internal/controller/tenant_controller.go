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
	"fmt"

	corev1 "k8s.io/api/core/v1"
	apiequality "k8s.io/apimachinery/pkg/api/equality"
	apierrors "k8s.io/apimachinery/pkg/api/errors"
	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/runtime"
	"k8s.io/apimachinery/pkg/types"
	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/client"
	"sigs.k8s.io/controller-runtime/pkg/handler"
	logf "sigs.k8s.io/controller-runtime/pkg/log"
	"sigs.k8s.io/controller-runtime/pkg/reconcile"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/operator/internal/profile"
)

const (
	managedByLabel    = "app.kubernetes.io/managed-by"
	tenantNameLabel   = "platform.example.io/tenant"
	tenantTeamLabel   = "platform.example.io/team"
	tenantEnvLabel    = "platform.example.io/environment"
	tenantUIDAnnot    = "platform.example.io/tenant-uid"
	managedByValue    = "kubernetes-tenant-platform"
	resourceQuotaName = "tenant-capacity"
	limitRangeName    = "tenant-defaults"
)

// TenantReconciler converges the Namespace derived from each Tenant.
type TenantReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=platform.example.io,resources=tenants,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;create;patch
// +kubebuilder:rbac:groups="",resources=resourcequotas;limitranges,verbs=get;list;watch;create;patch

// Reconcile reads the current Tenant intent and converges its derived Namespace.
// A missing Tenant is an expected deletion race; other API failures are returned
// so controller-runtime can apply its queue retry and backoff policy.
func (r *TenantReconciler) Reconcile(ctx context.Context, req ctrl.Request) (ctrl.Result, error) {
	logger := logf.FromContext(ctx).WithValues("tenant", req.Name)

	var tenant platformv1alpha1.Tenant
	if err := r.Get(ctx, req.NamespacedName, &tenant); err != nil {
		if apierrors.IsNotFound(err) {
			return ctrl.Result{}, nil
		}
		return ctrl.Result{}, err
	}

	logger.Info("reconciling Tenant",
		"team", tenant.Spec.Owner.Team,
		"environment", tenant.Spec.Environment,
		"resourceProfile", tenant.Spec.ResourceProfile,
		"networkProfile", tenant.Spec.NetworkProfile,
		"accessProfile", tenant.Spec.AccessProfile,
	)

	if err := r.reconcileNamespace(ctx, &tenant); err != nil {
		return ctrl.Result{}, err
	}
	policy, err := profile.ResolveResourcePolicy(tenant.Spec.ResourceProfile)
	if err != nil {
		return ctrl.Result{}, err
	}
	if err := r.reconcileResourceQuota(ctx, &tenant, policy); err != nil {
		return ctrl.Result{}, err
	}
	if err := r.reconcileLimitRange(ctx, &tenant, policy); err != nil {
		return ctrl.Result{}, err
	}

	return ctrl.Result{}, nil
}

func (r *TenantReconciler) reconcileNamespace(ctx context.Context, tenant *platformv1alpha1.Tenant) error {
	key := types.NamespacedName{Name: tenant.Name}
	namespace := &corev1.Namespace{}
	if err := r.Get(ctx, key, namespace); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get Namespace %q: %w", tenant.Name, err)
		}

		namespace = desiredNamespace(tenant)
		if err := r.Create(ctx, namespace); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create Namespace %q: %w", tenant.Name, err)
		}

		if err := r.Get(ctx, key, namespace); err != nil {
			return fmt.Errorf("get Namespace %q after create race: %w", tenant.Name, err)
		}
	}

	if !namespace.DeletionTimestamp.IsZero() {
		return fmt.Errorf("Namespace %q is terminating", namespace.Name)
	}
	if err := validateNamespaceOwnership(namespace, tenant); err != nil {
		return err
	}

	before := namespace.DeepCopy()
	setMapValue(&namespace.Labels, tenantTeamLabel, tenant.Spec.Owner.Team)
	setMapValue(&namespace.Labels, tenantEnvLabel, string(tenant.Spec.Environment))
	if namespace.Labels[tenantTeamLabel] == before.Labels[tenantTeamLabel] &&
		namespace.Labels[tenantEnvLabel] == before.Labels[tenantEnvLabel] {
		return nil
	}

	if err := r.Patch(ctx, namespace, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch Namespace %q metadata: %w", namespace.Name, err)
	}
	return nil
}

func desiredNamespace(tenant *platformv1alpha1.Tenant) *corev1.Namespace {
	return &corev1.Namespace{ObjectMeta: managedObjectMeta(tenant, tenant.Name, "")}
}

func managedObjectMeta(tenant *platformv1alpha1.Tenant, name, namespace string) metav1.ObjectMeta {
	return metav1.ObjectMeta{
		Name: name, Namespace: namespace,
		Labels: map[string]string{
			managedByLabel:  managedByValue,
			tenantNameLabel: tenant.Name,
			tenantTeamLabel: tenant.Spec.Owner.Team,
			tenantEnvLabel:  string(tenant.Spec.Environment),
		},
		Annotations: map[string]string{tenantUIDAnnot: string(tenant.UID)},
	}
}

func validateNamespaceOwnership(namespace *corev1.Namespace, tenant *platformv1alpha1.Tenant) error {
	if namespace.Labels[managedByLabel] != managedByValue ||
		namespace.Labels[tenantNameLabel] != tenant.Name ||
		namespace.Annotations[tenantUIDAnnot] != string(tenant.UID) {
		return fmt.Errorf("Namespace %q ownership conflicts with Tenant %q UID %q", namespace.Name, tenant.Name, tenant.UID)
	}
	return nil
}

func setMapValue(values *map[string]string, key, value string) {
	if *values == nil {
		*values = map[string]string{}
	}
	(*values)[key] = value
}

func (r *TenantReconciler) reconcileResourceQuota(ctx context.Context, tenant *platformv1alpha1.Tenant, policy profile.ResourcePolicy) error {
	key := types.NamespacedName{Name: resourceQuotaName, Namespace: tenant.Name}
	quota := &corev1.ResourceQuota{}
	if err := r.Get(ctx, key, quota); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get ResourceQuota %q: %w", key, err)
		}
		quota = desiredResourceQuota(tenant, policy)
		if err := r.Create(ctx, quota); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create ResourceQuota %q: %w", key, err)
		}
		if err := r.Get(ctx, key, quota); err != nil {
			return fmt.Errorf("get ResourceQuota %q after create race: %w", key, err)
		}
	}
	if err := validateManagedObjectOwnership("ResourceQuota", quota, tenant); err != nil {
		return err
	}

	before := quota.DeepCopy()
	reconcileDescriptiveMetadata(quota, tenant)
	quota.Spec.Hard = policy.Quota.DeepCopy()
	if apiequality.Semantic.DeepEqual(before.Labels, quota.Labels) &&
		apiequality.Semantic.DeepEqual(before.Spec.Hard, quota.Spec.Hard) {
		return nil
	}
	if err := r.Patch(ctx, quota, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch ResourceQuota %q: %w", key, err)
	}
	return nil
}

func desiredResourceQuota(tenant *platformv1alpha1.Tenant, policy profile.ResourcePolicy) *corev1.ResourceQuota {
	return &corev1.ResourceQuota{
		ObjectMeta: managedObjectMeta(tenant, resourceQuotaName, tenant.Name),
		Spec:       corev1.ResourceQuotaSpec{Hard: policy.Quota.DeepCopy()},
	}
}

func (r *TenantReconciler) reconcileLimitRange(ctx context.Context, tenant *platformv1alpha1.Tenant, policy profile.ResourcePolicy) error {
	key := types.NamespacedName{Name: limitRangeName, Namespace: tenant.Name}
	limits := &corev1.LimitRange{}
	if err := r.Get(ctx, key, limits); err != nil {
		if !apierrors.IsNotFound(err) {
			return fmt.Errorf("get LimitRange %q: %w", key, err)
		}
		limits = desiredLimitRange(tenant, policy)
		if err := r.Create(ctx, limits); err == nil {
			return nil
		} else if !apierrors.IsAlreadyExists(err) {
			return fmt.Errorf("create LimitRange %q: %w", key, err)
		}
		if err := r.Get(ctx, key, limits); err != nil {
			return fmt.Errorf("get LimitRange %q after create race: %w", key, err)
		}
	}
	if err := validateManagedObjectOwnership("LimitRange", limits, tenant); err != nil {
		return err
	}

	before := limits.DeepCopy()
	reconcileDescriptiveMetadata(limits, tenant)
	limits.Spec.Limits = desiredLimitItems(policy)
	if apiequality.Semantic.DeepEqual(before.Labels, limits.Labels) &&
		apiequality.Semantic.DeepEqual(before.Spec.Limits, limits.Spec.Limits) {
		return nil
	}
	if err := r.Patch(ctx, limits, client.MergeFrom(before)); err != nil {
		return fmt.Errorf("patch LimitRange %q: %w", key, err)
	}
	return nil
}

func desiredLimitRange(tenant *platformv1alpha1.Tenant, policy profile.ResourcePolicy) *corev1.LimitRange {
	return &corev1.LimitRange{
		ObjectMeta: managedObjectMeta(tenant, limitRangeName, tenant.Name),
		Spec:       corev1.LimitRangeSpec{Limits: desiredLimitItems(policy)},
	}
}

func desiredLimitItems(policy profile.ResourcePolicy) []corev1.LimitRangeItem {
	return []corev1.LimitRangeItem{{
		Type:           corev1.LimitTypeContainer,
		DefaultRequest: policy.DefaultRequest.DeepCopy(),
		Default:        policy.Default.DeepCopy(),
	}}
}

func validateManagedObjectOwnership(kind string, object client.Object, tenant *platformv1alpha1.Tenant) error {
	if object.GetLabels()[managedByLabel] != managedByValue ||
		object.GetLabels()[tenantNameLabel] != tenant.Name ||
		object.GetAnnotations()[tenantUIDAnnot] != string(tenant.UID) {
		return fmt.Errorf("%s %q ownership conflicts with Tenant %q UID %q", kind, object.GetName(), tenant.Name, tenant.UID)
	}
	return nil
}

func reconcileDescriptiveMetadata(object client.Object, tenant *platformv1alpha1.Tenant) {
	labels := object.GetLabels()
	setMapValue(&labels, tenantTeamLabel, tenant.Spec.Owner.Team)
	setMapValue(&labels, tenantEnvLabel, string(tenant.Spec.Environment))
	object.SetLabels(labels)
}

func requestsForManagedObject(_ context.Context, object client.Object) []reconcile.Request {
	labels := object.GetLabels()
	if labels[managedByLabel] != managedByValue || labels[tenantNameLabel] == "" {
		return nil
	}
	return []reconcile.Request{{NamespacedName: types.NamespacedName{Name: labels[tenantNameLabel]}}}
}

// SetupWithManager sets up the controller with the Manager.
func (r *TenantReconciler) SetupWithManager(mgr ctrl.Manager) error {
	return ctrl.NewControllerManagedBy(mgr).
		For(&platformv1alpha1.Tenant{}).
		Watches(&corev1.Namespace{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Watches(&corev1.ResourceQuota{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Watches(&corev1.LimitRange{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedObject)).
		Named("tenant").
		Complete(r)
}
