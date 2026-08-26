#!/usr/bin/env bash
set -euo pipefail
repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'network policy validation error: %s\n' "$*" >&2; exit 1; }

controller=operator/internal/controller/tenant_controller.go
resolver=operator/internal/profile/network_policy.go
role=operator/config/rbac/role.yaml
[[ -f "$resolver" ]] || fail 'network profile resolver is missing'
[[ -f operator/internal/profile/network_policy_test.go ]] || fail 'network policy tests are missing'
[[ -f docs/architecture/network-isolation.md ]] || fail 'network isolation documentation is missing'
for name in tenant-default-deny tenant-allow-dns tenant-allow-local tenant-profile-connectivity; do
  grep -q "$name" "$controller" || fail "policy name $name is missing"
done
for profile in NetworkProfileRestricted NetworkProfileInternal NetworkProfilePublicAPI; do
  grep -q "$profile" "$resolver" || fail "$profile mapping is missing"
done
grep -q 'kubernetes.io/metadata.name.*kube-system' "$controller" || fail 'portable DNS Namespace selector is missing'
grep -q 'ProtocolUDP' "$controller" && grep -q 'ProtocolTCP' "$controller" || fail 'DNS TCP/UDP rules are missing'
grep -q 'network-role' "$resolver" || fail 'trusted ingress namespace label is missing'
grep -q 'Watches(&networkingv1.NetworkPolicy{}' "$controller" || fail 'NetworkPolicy watch is missing'
if git grep -nE 'IPBlock|0\.0\.0\.0/0|::/0|CiliumNetworkPolicy|AuthorizationPolicy|Status\(\)\.(Update|Patch)|AddFinalizer|Delete\(ctx' -- \
  operator/internal/controller/tenant_controller.go operator/internal/profile/network_policy.go; then
  fail 'unrestricted/CNI-specific networking, status, finalizer, or deletion behavior exists'
fi
if grep -Eq '^  - (delete|deletecollection|update|\*)$|tenants/(status|finalizers)' "$role"; then
  fail 'generated RBAC exceeds non-destructive Stage 6 permissions'
fi
printf 'Fixed NetworkPolicy set, profile selectors, isolation boundaries, watches, and RBAC passed.\n'
