#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

fail() {
  printf 'resource policy validation error: %s\n' "$*" >&2
  exit 1
}

policy=operator/internal/profile/resource_policy.go
controller=operator/internal/controller/tenant_controller.go
role=operator/config/rbac/role.yaml

[[ -f "$policy" ]] || fail 'resource policy package is missing'
[[ -f operator/internal/profile/resource_policy_test.go ]] || fail 'resource policy tests are missing'
[[ -f docs/architecture/resource-policy.md ]] || fail 'resource policy documentation is missing'

for profile in ResourceProfileSmall ResourceProfileMedium ResourceProfileLarge; do
  grep -q "$profile" "$policy" || fail "$profile mapping is missing"
done
for resource_name in ResourceRequestsCPU ResourceRequestsMemory ResourceLimitsCPU ResourceLimitsMemory ResourcePods; do
  grep -q "$resource_name" "$policy" || fail "$resource_name quota is missing"
done
grep -q 'resourceQuotaName = "tenant-capacity"' "$controller" || fail 'deterministic ResourceQuota name is missing'
grep -q 'limitRangeName.*= "tenant-defaults"' "$controller" || fail 'deterministic LimitRange name is missing'
grep -q 'reconcileNamespace(ctx' "$controller" || fail 'Namespace prerequisite is missing'
grep -q 'reconcileResourceQuota(ctx' "$controller" || fail 'ResourceQuota reconciliation is missing'
grep -q 'reconcileLimitRange(ctx' "$controller" || fail 'LimitRange reconciliation is missing'
grep -q 'Watches(&corev1.ResourceQuota{}' "$controller" || fail 'ResourceQuota watch is missing'
grep -q 'Watches(&corev1.LimitRange{}' "$controller" || fail 'LimitRange watch is missing'

if git grep -nE 'OwnerReferences:|SetControllerReference|Owns\(|Delete\(ctx,|Status\(\)\.(Update|Patch)|AddFinalizer|RequeueAfter' -- \
  operator/internal/controller/tenant_controller.go; then
  fail 'forbidden deletion, owner reference, status, finalizer, or polling behavior exists'
fi
if git grep -nE 'ServiceAccount|ClusterRoleBinding|CiliumNetworkPolicy|AuthorizationPolicy' -- operator/internal/controller ':!operator/internal/controller/*_test.go'; then
  fail 'post-Stage-6 implementation exists'
fi
if grep -Eq '^  - (delete|deletecollection|update|\*)$|^  - (serviceaccounts|clusterroles|clusterrolebindings)$|tenants/(status|finalizers)' "$role"; then
  fail 'generated manager RBAC exceeds Stage 6'
fi

printf 'Resource profile definitions, capacity reconciliation, watches, and RBAC passed.\n'
