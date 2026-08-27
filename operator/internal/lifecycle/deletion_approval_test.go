// Copyright 2026.
// Licensed under the Apache License, Version 2.0 (the "License");

package lifecycle

import (
	"testing"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
)

func TestDestructiveDeletionApproved(t *testing.T) {
	approved := &platformv1alpha1.Tenant{
		ObjectMeta: metav1.ObjectMeta{UID: "tenant-a", Annotations: map[string]string{DeletionApprovalUIDAnnotation: "tenant-a"}},
		Spec:       platformv1alpha1.TenantSpec{DeletionPolicy: platformv1alpha1.TenantDeletionPolicyDelete},
	}
	if !DestructiveDeletionApproved(approved) {
		t.Fatal("expected exact UID approval")
	}
	for name, tenant := range map[string]*platformv1alpha1.Tenant{
		"nil":            nil,
		"retain":         {Spec: platformv1alpha1.TenantSpec{DeletionPolicy: platformv1alpha1.TenantDeletionPolicyRetain}},
		"missing":        {ObjectMeta: metav1.ObjectMeta{UID: "tenant-a"}, Spec: platformv1alpha1.TenantSpec{DeletionPolicy: platformv1alpha1.TenantDeletionPolicyDelete}},
		"wrong UID":      {ObjectMeta: metav1.ObjectMeta{UID: "tenant-b", Annotations: map[string]string{DeletionApprovalUIDAnnotation: "tenant-a"}}, Spec: platformv1alpha1.TenantSpec{DeletionPolicy: platformv1alpha1.TenantDeletionPolicyDelete}},
		"empty UID":      {ObjectMeta: metav1.ObjectMeta{Annotations: map[string]string{DeletionApprovalUIDAnnotation: ""}}, Spec: platformv1alpha1.TenantSpec{DeletionPolicy: platformv1alpha1.TenantDeletionPolicyDelete}},
		"empty approval": {ObjectMeta: metav1.ObjectMeta{UID: "tenant-a", Annotations: map[string]string{DeletionApprovalUIDAnnotation: ""}}, Spec: platformv1alpha1.TenantSpec{DeletionPolicy: platformv1alpha1.TenantDeletionPolicyDelete}},
	} {
		if DestructiveDeletionApproved(tenant) {
			t.Fatalf("%s unexpectedly approved", name)
		}
	}
}
