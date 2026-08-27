#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'multi-tenancy security validation error: %s\n' "$*" >&2; exit 1; }

policy=operator/internal/security/pod_security.go
controller=operator/internal/controller/tenant_controller.go
controller_tests=operator/internal/controller/tenant_controller_test.go
access=operator/internal/profile/access_policy.go
access_tests=operator/internal/profile/access_policy_test.go
manager=operator/config/manager/manager.yaml
role=operator/config/rbac/role.yaml
webhook=operator/config/webhook/manifests.yaml
api=operator/api/v1alpha1/tenant_types.go

[[ -f "$policy" ]] || fail 'central Pod Security Admission policy is missing'
for label in enforce enforce-version audit audit-version warn warn-version; do
  grep -q "pod-security.kubernetes.io/$label" "$policy" || fail "PSA label $label is missing"
done
grep -q 'EnforceLevel:.*PodSecurityRestricted' "$policy" || fail 'Restricted enforcement is missing'
grep -q 'EnforceVersion:.*PodSecurityV135' "$policy" || fail 'v1.35 enforcement pin is missing'
grep -q 'AuditLevel:.*PodSecurityRestricted' "$policy" || fail 'Restricted audit is missing'
grep -q 'AuditVersion:.*PodSecurityLatest' "$policy" || fail 'latest audit is missing'
grep -q 'WarnLevel:.*PodSecurityRestricted' "$policy" || fail 'Restricted warning is missing'
grep -q 'WarnVersion:.*PodSecurityLatest' "$policy" || fail 'latest warning is missing'
grep -q 'TenantPodSecurityPolicy.Labels()' "$controller" || fail 'Namespace reconciliation does not own PSA labels'
grep -q 'desiredNamespace' "$controller" || fail 'Namespace creation helper is missing'
grep -q 'PodSecurityEnforceLabel.*"privileged"' "$controller_tests" || fail 'privileged drift test is missing'
grep -q 'delete(namespace.Labels, platformsecurity.PodSecurityAuditLabel)' "$controller_tests" || fail 'PSA removal test is missing'

if grep -Eq 'securityProfile|podSecurityLevel|podSecurityVersion|allowHostNetwork|privileged.*json:' "$api"; then
  fail 'Tenant exposes a forbidden security profile or privileged option'
fi
if find operator -type f \( -name '*.go' -o -name '*.yaml' -o -name '*.yml' \) \
  ! -path 'operator/AGENTS.md' -print0 | xargs -0 grep -Eil 'kind: (ClusterPolicy|ConstraintTemplate|Constraint|ValidatingAdmissionPolicy)|kyverno.io|gatekeeper.sh|openpolicyagent' | grep -q .; then
  fail 'third-party or duplicate admission policy implementation exists'
fi

if grep -Eq '"(secrets|namespaces|roles|rolebindings|resourcequotas|limitranges|networkpolicies|bind|escalate|impersonate|\*)"' "$access"; then
  fail 'Tenant access profile contains forbidden policy authority'
fi
for forbidden in secrets namespaces roles rolebindings clusterroles clusterrolebindings resourcequotas limitranges networkpolicies; do
  grep -q "\"$forbidden\"" "$access_tests" || fail "RBAC test does not protect $forbidden"
done

expected_role_hash='d985ed513ef77b08b486004331d43d6057b6defa090663caae8866e30573cf32'
[[ "$(sha256sum "$role" | cut -d' ' -f1)" == "$expected_role_hash" ]] || fail 'manager ClusterRole changed from the Stage 10 least-privilege contract'
if grep -Eq 'deletecollection|^  - \*$|admissionregistration.k8s.io|cert-manager.io' "$role"; then fail 'manager RBAC is over-broad'; fi

grep -q 'runAsNonRoot: true' "$manager" || fail 'manager Pod is not non-root'
grep -q 'type: RuntimeDefault' "$manager" || fail 'manager seccomp is not RuntimeDefault'
grep -q 'allowPrivilegeEscalation: false' "$manager" || fail 'manager allows privilege escalation'
grep -q 'readOnlyRootFilesystem: true' "$manager" || fail 'manager root filesystem is writable'
grep -A3 'capabilities:' "$manager" | grep -q 'ALL' || fail 'manager does not drop all capabilities'
if grep -Eq '^\s*(hostNetwork|hostPID|hostIPC):|hostPath:' "$manager"; then fail 'manager uses host namespaces or hostPath'; fi
grep -q 'readOnly: true' operator/config/default/manager_webhook_patch.yaml || fail 'webhook certificate mount is not read-only'

[[ "$(grep -c '^kind: ValidatingWebhookConfiguration$' "$webhook")" -eq 1 ]] || fail 'unexpected webhook count'
[[ "$(grep -c '^    - DELETE$' "$webhook")" -eq 1 ]] || fail 'Tenant webhook is not DELETE-only'
if grep -Eq '^    - (CREATE|UPDATE|CONNECT|\*)$' "$webhook"; then fail 'Tenant webhook boundary expanded'; fi

[[ -f docs/security/threat-model.md && -f docs/security/control-matrix.md ]] || fail 'threat model or control matrix is missing'
[[ -f docs/architecture/multi-tenancy-security.md && -f docs/architecture/pod-security.md ]] || fail 'security architecture documentation is missing'
printf 'Restricted PSA, Tenant RBAC, manager runtime, webhook, and policy-engine boundaries passed.\n'
