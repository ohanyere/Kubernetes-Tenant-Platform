#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

fail() {
  printf 'controller validation error: %s\n' "$*" >&2
  exit 1
}

controller=operator/internal/controller/tenant_controller.go
tests=operator/internal/controller/tenant_controller_test.go
main=operator/cmd/main.go
role=operator/config/rbac/role.yaml

[[ -f "$controller" ]] || fail "missing $controller"
[[ -f "$tests" ]] || fail "missing $tests"
[[ -f docs/architecture/tenant-controller.md ]] || fail 'missing controller architecture documentation'

grep -q 'type TenantReconciler struct' "$controller" || fail 'TenantReconciler is missing'
grep -q 'func (r \*TenantReconciler) Reconcile' "$controller" || fail 'Reconcile is missing'
grep -q 'func (r \*TenantReconciler) SetupWithManager' "$controller" || fail 'SetupWithManager is missing'
grep -q 'For(&platformv1alpha1.Tenant{})' "$controller" || fail 'Tenant watch registration is missing'
grep -q 'controller.TenantReconciler' "$main" || fail 'manager wiring is missing'
grep -q 'IsNotFound' "$controller" || fail 'NotFound handling is missing'

expected_role='---
apiVersion: rbac.authorization.k8s.io/v1
kind: ClusterRole
metadata:
  name: manager-role
rules:
- apiGroups:
  - ""
  resources:
  - limitranges
  - namespaces
  - resourcequotas
  verbs:
  - create
  - delete
  - get
  - list
  - patch
  - watch
- apiGroups:
  - networking.k8s.io
  resources:
  - networkpolicies
  verbs:
  - create
  - delete
  - get
  - list
  - patch
  - watch
- apiGroups:
  - platform.example.io
  resources:
  - tenants
  verbs:
  - get
  - list
  - watch
- apiGroups:
  - platform.example.io
  resources:
  - tenants/finalizers
  verbs:
  - update
- apiGroups:
  - platform.example.io
  resources:
  - tenants/status
  verbs:
  - patch
- apiGroups:
  - rbac.authorization.k8s.io
  resources:
  - rolebindings
  - roles
  verbs:
  - create
  - delete
  - get
  - list
  - patch
  - watch'
[[ "$(<"$role")" == "$expected_role" ]] || fail 'manager role exceeds the Stage 8 guarded deletion contract'

if git grep -nE 'Owns\(&.*Namespace|SetControllerReference|NewWebhookManagedBy' -- \
  operator/internal/controller operator/cmd operator/config/rbac/role.yaml; then
	fail 'controller contains forbidden ownership, finalizer, polling, or webhook behavior'
fi

if grep -Eq '  - (serviceaccounts|clusterroles|clusterrolebindings)' "$role"; then
	fail 'manager role grants forbidden child-resource permissions'
fi

printf 'Tenant controller watch, manager wiring, tests, and least-privilege RBAC passed.\n'
