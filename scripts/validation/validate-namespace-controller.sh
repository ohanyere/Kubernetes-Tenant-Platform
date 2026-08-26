#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

fail() {
  printf 'namespace controller validation error: %s\n' "$*" >&2
  exit 1
}

controller=operator/internal/controller/tenant_controller.go
role=operator/config/rbac/role.yaml

grep -q 'func (r \*TenantReconciler) reconcileNamespace' "$controller" || fail 'Namespace reconciliation helper is missing'
grep -q 'Watches(&corev1.Namespace{}' "$controller" || fail 'explicit Namespace watch is missing'
grep -q 'platform.example.io/tenant-uid' "$controller" || fail 'Tenant UID ownership marker is missing'
grep -q 'client.MergeFrom' "$controller" || fail 'metadata-preserving merge patch is missing'

if git grep -nE 'OwnerReferences:|SetControllerReference|Owns\(&.*Namespace|Delete\(ctx,.*[Nn]amespace|Status\(\)\.(Update|Patch)|AddFinalizer|RequeueAfter' -- \
  operator/internal/controller/tenant_controller.go; then
  fail 'forbidden owner reference, deletion, status, finalizer, or periodic requeue behavior exists'
fi

if git grep -nE 'ServiceAccount|ClusterRoleBinding|CiliumNetworkPolicy|AuthorizationPolicy' -- operator/internal/controller ':!operator/internal/controller/*_test.go'; then
  fail 'post-Stage-6 child-resource implementation exists'
fi

grep -q 'resources:' "$role" || fail 'generated manager role has no resources'
grep -q '  - namespaces' "$role" || fail 'Namespace RBAC is missing'
if grep -Eq '^  - (delete|deletecollection|update)$' "$role"; then
  fail 'manager role grants forbidden Namespace mutation verbs'
fi
if grep -Eq 'tenants/(status|finalizers)' "$role"; then
  fail 'manager role grants Tenant status or finalizer access'
fi

printf 'Namespace convergence, ownership, watch, and lifecycle boundaries passed.\n'
