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

package v1alpha1

import (
	"context"
	"errors"

	ctrl "sigs.k8s.io/controller-runtime"
	"sigs.k8s.io/controller-runtime/pkg/webhook/admission"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/operator/internal/lifecycle"
	platformmetrics "example.invalid/kubernetes-tenant-platform/operator/internal/metrics"
)

// SetupTenantWebhookWithManager registers the webhook for Tenant in the manager.
func SetupTenantWebhookWithManager(mgr ctrl.Manager) error {
	return ctrl.NewWebhookManagedBy(mgr, &platformv1alpha1.Tenant{}).
		WithValidator(&TenantCustomValidator{}).
		Complete()
}

// +kubebuilder:webhook:path=/validate-platform-example-io-v1alpha1-tenant,mutating=false,failurePolicy=fail,sideEffects=None,groups=platform.example.io,resources=tenants,verbs=delete,versions=v1alpha1,name=vtenant.platform.example.io,admissionReviewVersions=v1,matchPolicy=Equivalent,timeoutSeconds=5

// TenantCustomValidator struct is responsible for validating the Tenant resource
// when it is created, updated, or deleted.
//
// NOTE: The +kubebuilder:object:generate=false marker prevents controller-gen from generating DeepCopy methods,
// as this struct is used only for temporary operations and does not need to be deeply copied.
type TenantCustomValidator struct{}

// ValidateCreate implements webhook.CustomValidator so a webhook will be registered for the type Tenant.
func (v *TenantCustomValidator) ValidateCreate(_ context.Context, obj *platformv1alpha1.Tenant) (admission.Warnings, error) {
	return nil, nil
}

// ValidateUpdate implements webhook.CustomValidator so a webhook will be registered for the type Tenant.
func (v *TenantCustomValidator) ValidateUpdate(_ context.Context, oldObj, newObj *platformv1alpha1.Tenant) (admission.Warnings, error) {
	return nil, nil
}

// ValidateDelete implements webhook.CustomValidator so a webhook will be registered for the type Tenant.
func (v *TenantCustomValidator) ValidateDelete(_ context.Context, obj *platformv1alpha1.Tenant) (admission.Warnings, error) {
	switch obj.Spec.DeletionPolicy {
	case platformv1alpha1.TenantDeletionPolicyRetain:
		return nil, nil
	case platformv1alpha1.TenantDeletionPolicyDelete:
		if lifecycle.DestructiveDeletionApproved(obj) {
			return nil, nil
		}
		platformmetrics.ObserveAdmissionRejection(platformmetrics.ReasonApprovalMissing)
		return nil, errors.New("destructive Tenant deletion requires approval bound to the current Tenant UID")
	default:
		platformmetrics.ObserveAdmissionRejection(platformmetrics.ReasonInvalidPolicy)
		return nil, errors.New("Tenant deletion policy is invalid")
	}
}
