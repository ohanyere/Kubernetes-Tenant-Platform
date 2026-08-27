// Copyright 2026.
// Licensed under the Apache License, Version 2.0 (the "License");

package security

import (
	"reflect"
	"testing"
)

func TestTenantPodSecurityPolicy(t *testing.T) {
	want := map[string]string{
		"pod-security.kubernetes.io/enforce":         "restricted",
		"pod-security.kubernetes.io/enforce-version": "v1.35",
		"pod-security.kubernetes.io/audit":           "restricted",
		"pod-security.kubernetes.io/audit-version":   "latest",
		"pod-security.kubernetes.io/warn":            "restricted",
		"pod-security.kubernetes.io/warn-version":    "latest",
	}
	if got := TenantPodSecurityPolicy.Labels(); !reflect.DeepEqual(got, want) {
		t.Fatalf("TenantPodSecurityPolicy labels = %#v, want %#v", got, want)
	}
	first := TenantPodSecurityPolicy.Labels()
	first[PodSecurityEnforceLabel] = "privileged"
	if TenantPodSecurityPolicy.Labels()[PodSecurityEnforceLabel] != PodSecurityRestricted {
		t.Fatal("Labels returned shared mutable state")
	}
}
