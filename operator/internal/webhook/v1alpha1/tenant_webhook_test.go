// Copyright 2026.
// Licensed under the Apache License, Version 2.0 (the "License");

package v1alpha1

import (
	"context"
	"reflect"
	"strings"
	"testing"

	"github.com/prometheus/client_golang/prometheus/testutil"

	metav1 "k8s.io/apimachinery/pkg/apis/meta/v1"
	"k8s.io/apimachinery/pkg/types"

	platformv1alpha1 "example.invalid/kubernetes-tenant-platform/operator/api/v1alpha1"
	"example.invalid/kubernetes-tenant-platform/operator/internal/lifecycle"
	platformmetrics "example.invalid/kubernetes-tenant-platform/operator/internal/metrics"
)

func TestTenantValidateDelete(t *testing.T) {
	tests := []struct {
		name       string
		policy     platformv1alpha1.TenantDeletionPolicy
		uid        types.UID
		approval   *string
		wantErr    bool
		wantPhrase string
	}{
		{name: "retain without approval", policy: platformv1alpha1.TenantDeletionPolicyRetain},
		{name: "approved destructive delete", policy: platformv1alpha1.TenantDeletionPolicyDelete, uid: "tenant-a", approval: stringPtr("tenant-a")},
		{name: "missing approval", policy: platformv1alpha1.TenantDeletionPolicyDelete, uid: "tenant-a", wantErr: true, wantPhrase: "approval bound to the current Tenant UID"},
		{name: "wrong approval", policy: platformv1alpha1.TenantDeletionPolicyDelete, uid: "tenant-b", approval: stringPtr("tenant-a"), wantErr: true, wantPhrase: "approval bound to the current Tenant UID"},
		{name: "empty approval", policy: platformv1alpha1.TenantDeletionPolicyDelete, uid: "tenant-a", approval: stringPtr(""), wantErr: true, wantPhrase: "approval bound to the current Tenant UID"},
		{name: "empty Tenant UID", policy: platformv1alpha1.TenantDeletionPolicyDelete, approval: stringPtr(""), wantErr: true, wantPhrase: "approval bound to the current Tenant UID"},
		{name: "unknown policy", policy: "impossible", uid: "tenant-a", wantErr: true, wantPhrase: "policy is invalid"},
	}
	validator := &TenantCustomValidator{}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			tenant := &platformv1alpha1.Tenant{ObjectMeta: metav1.ObjectMeta{UID: tt.uid}, Spec: platformv1alpha1.TenantSpec{DeletionPolicy: tt.policy}}
			if tt.approval != nil {
				tenant.Annotations = map[string]string{lifecycle.DeletionApprovalUIDAnnotation: *tt.approval}
			}
			before := tenant.DeepCopy()
			_, err := validator.ValidateDelete(context.Background(), tenant)
			if (err != nil) != tt.wantErr {
				t.Fatalf("ValidateDelete() error = %v, wantErr %v", err, tt.wantErr)
			}
			if err != nil && !strings.Contains(err.Error(), tt.wantPhrase) {
				t.Fatalf("ValidateDelete() error = %q, want phrase %q", err, tt.wantPhrase)
			}
			if !reflect.DeepEqual(before, tenant) {
				t.Fatal("ValidateDelete mutated Tenant")
			}
		})
	}
}

func TestTenantDeleteAdmissionRejectionMetric(t *testing.T) {
	validator := &TenantCustomValidator{}
	counter := platformmetrics.AdmissionRejectionsCollector().WithLabelValues(platformmetrics.ReasonApprovalMissing)
	before := testutil.ToFloat64(counter)
	rejected := &platformv1alpha1.Tenant{ObjectMeta: metav1.ObjectMeta{UID: "tenant-a"}, Spec: platformv1alpha1.TenantSpec{DeletionPolicy: platformv1alpha1.TenantDeletionPolicyDelete}}
	if _, err := validator.ValidateDelete(context.Background(), rejected); err == nil {
		t.Fatal("unapproved DELETE was accepted")
	}
	afterRejection := testutil.ToFloat64(counter)
	if afterRejection != before+1 {
		t.Fatalf("rejection delta = %v, want 1", afterRejection-before)
	}
	approved := rejected.DeepCopy()
	approved.Annotations = map[string]string{lifecycle.DeletionApprovalUIDAnnotation: string(approved.UID)}
	if _, err := validator.ValidateDelete(context.Background(), approved); err != nil {
		t.Fatalf("approved DELETE rejected: %v", err)
	}
	if afterApproval := testutil.ToFloat64(counter); afterApproval != afterRejection {
		t.Fatalf("approved DELETE changed rejection counter by %v", afterApproval-afterRejection)
	}
}

func stringPtr(value string) *string { return &value }
