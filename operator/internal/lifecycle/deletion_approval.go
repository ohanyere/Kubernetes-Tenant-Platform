// Copyright 2026.
// Licensed under the Apache License, Version 2.0 (the "License");

package lifecycle

import platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"

// DeletionApprovalUIDAnnotation binds destructive approval to one Tenant instance.
const DeletionApprovalUIDAnnotation = "platform.example.io/deletion-approved-uid"

// DestructiveDeletionApproved reports whether a delete-policy Tenant has a
// non-empty UID and an approval annotation matching that exact UID.
func DestructiveDeletionApproved(tenant *platformv1alpha1.Tenant) bool {
	if tenant == nil || tenant.Spec.DeletionPolicy != platformv1alpha1.TenantDeletionPolicyDelete || tenant.UID == "" {
		return false
	}
	return tenant.Annotations[DeletionApprovalUIDAnnotation] == string(tenant.UID)
}
