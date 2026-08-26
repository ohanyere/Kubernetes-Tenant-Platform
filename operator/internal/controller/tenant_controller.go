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
)

const (
	managedByLabel  = "app.kubernetes.io/managed-by"
	tenantNameLabel = "platform.example.io/tenant"
	tenantTeamLabel = "platform.example.io/team"
	tenantEnvLabel  = "platform.example.io/environment"
	tenantUIDAnnot  = "platform.example.io/tenant-uid"
	managedByValue  = "kubernetes-tenant-platform"
)

// TenantReconciler converges the Namespace derived from each Tenant.
type TenantReconciler struct {
	client.Client
	Scheme *runtime.Scheme
}

// +kubebuilder:rbac:groups=platform.example.io,resources=tenants,verbs=get;list;watch
// +kubebuilder:rbac:groups="",resources=namespaces,verbs=get;list;watch;create;patch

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
	return &corev1.Namespace{ObjectMeta: metav1.ObjectMeta{
		Name: tenant.Name,
		Labels: map[string]string{
			managedByLabel:  managedByValue,
			tenantNameLabel: tenant.Name,
			tenantTeamLabel: tenant.Spec.Owner.Team,
			tenantEnvLabel:  string(tenant.Spec.Environment),
		},
		Annotations: map[string]string{tenantUIDAnnot: string(tenant.UID)},
	}}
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

func requestsForManagedNamespace(_ context.Context, object client.Object) []reconcile.Request {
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
		Watches(&corev1.Namespace{}, handler.EnqueueRequestsFromMapFunc(requestsForManagedNamespace)).
		Named("tenant").
		Complete(r)
}
