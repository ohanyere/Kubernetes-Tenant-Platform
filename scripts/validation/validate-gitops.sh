#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"
fail() { printf 'GitOps validation error: %s\n' "$*" >&2; exit 1; }

project=gitops/argocd/tenant-project.yaml
applications=gitops/argocd/tenant-applicationset.yaml
tree=gitops/examples/tenant-repository/tenants
[[ -f "$project" && -f "$applications" ]] || fail 'bounded Argo CD manifests are missing'
[[ -d "$tree/environments" ]] || fail 'example desired-state tree is missing'

tenant_files=0
while IFS= read -r file; do
  tenant_files=$((tenant_files + 1))
  [[ "$file" =~ ^$tree/environments/[^/]+/[^/]+/[^/]+\.ya?ml$ ]] || fail "non-deterministic Tenant path: $file"
  [[ "$(awk '$1 == "kind:" {print $2; exit}' "$file")" == Tenant ]] || fail "non-Tenant resource in desired-state tree: $file"
  if grep -Eq '^[[:space:]]*(status|uid|resourceVersion|generation|managedFields|finalizers):|deletion-approved-uid|kind:[[:space:]]*(Namespace|ResourceQuota|LimitRange|Role|RoleBinding|NetworkPolicy|Secret)' "$file"; then
    fail "runtime metadata, secret, or controller-owned resource in $file"
  fi
  if grep -Eiq '(password|secret|token|privateKey|connectionString):' "$file"; then
    fail "obvious secret-bearing field in $file"
  fi
done < <(find "$tree" -type f \( -name '*.yaml' -o -name '*.yml' \) -print | sort)
(( tenant_files > 0 )) || fail 'no Tenant example validates the repository contract'

grep -q 'kind: Tenant' "$project" || fail 'AppProject does not allow Tenant'
grep -q 'group: platform.example.io' "$project" || fail 'AppProject Tenant group missing'
if sed -n '/clusterResourceWhitelist:/,/namespaceResourceBlacklist:/p' "$project" | grep -q 'kind: "\*"'; then
  fail 'AppProject grants wildcard cluster resources'
fi
grep -q 'kind: ApplicationSet' "$applications" || fail 'bounded ApplicationSet missing'
grep -q 'list:' "$applications" || fail 'ApplicationSet must use a bounded list generator'
! grep -Eq 'git:|directories:' "$applications" || fail 'per-directory/per-Tenant generator is forbidden'
[[ "$(grep -c '^          - environment:' "$applications")" -eq 3 ]] || fail 'expected exactly three environment partitions'
grep -q 'recurse: true' "$applications" || fail 'Tenant directories are not recursive'
grep -q 'prune: true' "$applications" || fail 'approved Git removal cannot prune'
grep -q 'selfHeal: true' "$applications" || fail 'Git spec drift is not self-healed'
grep -q 'RespectIgnoreDifferences=true' "$applications" || fail 'ignore ownership is not respected'
grep -q '/status' "$applications" || fail 'runtime status is not ignored'
grep -q '/metadata/finalizers' "$applications" || fail 'controller finalizers are not ignored'
grep -q 'deletion-approved-uid' "$applications" || fail 'ephemeral approval is not ignored'
! grep -q '/spec' "$applications" || fail 'Tenant.spec must never be ignored'

grep -q 'TENANT_WRITE_MODE: gitops' apps/platform-api/config/config-map.yaml || fail 'production API is not fail-closed in GitOps mode'
grep -q 'verbs: \[get, list, watch, patch\]' apps/platform-api/config/rbac.yaml || fail 'production API Tenant RBAC is broader than read plus approval patch'
[[ -f apps/platform-api/config/direct/kustomization.yaml ]] || fail 'explicit direct-development overlay missing'
! git grep -nEi '(github\.com|argocd|kubernetes\.default)' -- 'apps/web/src/**/*' ':!apps/web/src/**/*.test.*' || fail 'browser code references GitHub, Argo CD, or Kubernetes directly'

for protected in \
  operator/config/crd/bases/platform.example.io_tenants.yaml \
  operator/internal/webhook/v1alpha1/tenant_webhook.go \
  operator/config/manager/manager.yaml; do
  git diff --quiet 3dafe84 -- "$protected" || fail "Stage 13 protected file changed: $protected"
done
controller=operator/internal/controller/tenant_controller.go
cmp -s "$controller" <(git show 3dafe84:"$controller" | sed \
  's/resources=tenants,verbs=get;list;watch$/resources=tenants,verbs=get;list;watch;update/') || \
  fail "Stage 13 protected file changed beyond the Tenant update RBAC fix: $controller"

printf 'GitOps source-of-truth, bounded Argo CD, security, and preservation checks passed.\n'
