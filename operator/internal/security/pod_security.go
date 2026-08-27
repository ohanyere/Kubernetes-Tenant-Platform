// Copyright 2026.
// Licensed under the Apache License, Version 2.0 (the "License");

package security

const (
	PodSecurityEnforceLabel        = "pod-security.kubernetes.io/enforce"
	PodSecurityEnforceVersionLabel = "pod-security.kubernetes.io/enforce-version"
	PodSecurityAuditLabel          = "pod-security.kubernetes.io/audit"
	PodSecurityAuditVersionLabel   = "pod-security.kubernetes.io/audit-version"
	PodSecurityWarnLabel           = "pod-security.kubernetes.io/warn"
	PodSecurityWarnVersionLabel    = "pod-security.kubernetes.io/warn-version"

	PodSecurityRestricted = "restricted"
	PodSecurityV135       = "v1.35"
	PodSecurityLatest     = "latest"
)

// PodSecurityAdmissionPolicy is the platform-owned workload security baseline
// applied uniformly to every ordinary Tenant Namespace.
type PodSecurityAdmissionPolicy struct {
	EnforceLevel   string
	EnforceVersion string
	AuditLevel     string
	AuditVersion   string
	WarnLevel      string
	WarnVersion    string
}

// TenantPodSecurityPolicy is pinned for enforcement while warning and auditing
// against the cluster's latest Restricted standard.
var TenantPodSecurityPolicy = PodSecurityAdmissionPolicy{
	EnforceLevel:   PodSecurityRestricted,
	EnforceVersion: PodSecurityV135,
	AuditLevel:     PodSecurityRestricted,
	AuditVersion:   PodSecurityLatest,
	WarnLevel:      PodSecurityRestricted,
	WarnVersion:    PodSecurityLatest,
}

// Labels returns a fresh map of platform-owned Pod Security Admission labels.
func (p PodSecurityAdmissionPolicy) Labels() map[string]string {
	return map[string]string{
		PodSecurityEnforceLabel:        p.EnforceLevel,
		PodSecurityEnforceVersionLabel: p.EnforceVersion,
		PodSecurityAuditLabel:          p.AuditLevel,
		PodSecurityAuditVersionLabel:   p.AuditVersion,
		PodSecurityWarnLabel:           p.WarnLevel,
		PodSecurityWarnVersionLabel:    p.WarnVersion,
	}
}
