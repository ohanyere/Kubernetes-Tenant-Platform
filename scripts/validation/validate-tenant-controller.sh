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
  - platform.example.io
  resources:
  - tenants
  verbs:
  - get
  - list
  - watch'
[[ "$(<"$role")" == "$expected_role" ]] || fail 'manager role is not exactly Tenant get/list/watch'

if git grep -nE 'Owns\(&.*Namespace|corev1\.Namespace\{|Status\(\)\.(Update|Patch)|tenants/status|tenants/finalizers|RequeueAfter|AddFinalizer|SetControllerReference|NewWebhookManagedBy' -- \
  operator/internal/controller operator/cmd operator/config/rbac/role.yaml; then
  fail 'controller contains mutation, child watch, status/finalizer access, polling, ownership, or webhook behavior'
fi

if grep -Eq 'resources:.*(namespaces|resourcequotas|limitranges|serviceaccounts|roles|rolebindings|networkpolicies)' "$role"; then
  fail 'manager role grants child-resource permissions'
fi

printf 'Tenant controller watch, manager wiring, tests, and least-privilege RBAC passed.\n'
