#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'access control validation error: %s\n' "$*" >&2; exit 1; }

controller=operator/internal/controller/tenant_controller.go
policy=operator/internal/profile/access_policy.go
binding='operator/internal/controller/tenant_controller.go'
role=operator/config/rbac/role.yaml

[[ -f operator/internal/identity/team.go ]] || fail 'team identity mapping is missing'
[[ -f "$policy" ]] || fail 'access policy resolver is missing'
[[ -f docs/architecture/access-control.md ]] || fail 'access architecture documentation is missing'
grep -q 'tenantRoleName.*= "tenant-access"' "$controller" || fail 'deterministic Role name is missing'
grep -q 'tenantBindingName.*= "tenant-team-access"' "$controller" || fail 'deterministic RoleBinding name is missing'
grep -q 'Kind: rbacv1.GroupKind' "$binding" || fail 'RoleBinding Group subject is missing'
grep -q 'Watches(&rbacv1.Role{}' "$controller" || fail 'Role watch is missing'
grep -q 'Watches(&rbacv1.RoleBinding{}' "$controller" || fail 'RoleBinding watch is missing'
for profile in AccessProfileReadOnly AccessProfileStandard AccessProfileElevatedOperations; do
  grep -q "$profile" "$policy" || fail "$profile mapping is missing"
done

if git grep -nE 'Kind: rbacv1.UserKind|Kind: "User"|ServiceAccount\{|ClusterRole\{|ClusterRoleBinding\{|NetworkPolicy\{' -- \
  operator/internal ':!operator/internal/**/*_test.go'; then
  fail 'individual users, workload identities, cluster RBAC, or network policy provisioning exists'
fi
if grep -Eq '"(secrets|bind|escalate|impersonate|\*)"' "$policy"; then
  fail 'access profiles contain forbidden privileges or Secrets access'
fi
if grep -Eq '^  - (delete|deletecollection|update|\*)$|^  - (serviceaccounts|clusterroles|clusterrolebindings|networkpolicies)$|tenants/(status|finalizers)' "$role"; then
  fail 'generated manager RBAC exceeds Stage 5'
fi

printf 'Team identity, access profiles, namespaced RBAC reconciliation, and security boundaries passed.\n'
