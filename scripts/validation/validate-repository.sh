#!/usr/bin/env bash
set -euo pipefail

repo_root="$(cd "$(dirname "${BASH_SOURCE[0]}")/../.." && pwd)"
cd "$repo_root"

fail() {
  printf 'validation error: %s\n' "$*" >&2
  exit 1
}

required_dirs=(
  operator apps/platform-api apps/web gitops platform
  docs/architecture docs/adr docs/product scripts/validation tests .github/workflows
)
required_files=(
  README.md Makefile .gitignore operator/PROJECT operator/go.mod operator/cmd/main.go
  operator/api/v1alpha1/groupversion_info.go operator/api/v1alpha1/tenant_types.go
  operator/api/v1alpha1/zz_generated.deepcopy.go
  operator/config/crd/bases/platform.example.io_tenants.yaml
  operator/config/samples/platform_v1alpha1_tenant.yaml
  operator/config/samples/platform_v1alpha1_tenant_minimal.yaml
  operator/internal/controller/tenant_controller.go
  operator/internal/controller/tenant_controller_test.go
  operator/internal/controller/suite_test.go
  operator/internal/profile/resource_policy.go operator/internal/profile/resource_policy_test.go
  operator/internal/profile/access_policy.go operator/internal/profile/access_policy_test.go
  operator/internal/profile/network_policy.go operator/internal/profile/network_policy_test.go
  operator/internal/identity/team.go operator/internal/identity/team_test.go
  docs/architecture/overview.md docs/architecture/security.md
  docs/architecture/testing.md docs/architecture/toolchain.md docs/architecture/tenant-api.md
  docs/architecture/tenant-controller.md
  docs/architecture/namespace-reconciliation.md
  docs/architecture/resource-policy.md
  docs/architecture/access-control.md
  docs/architecture/network-isolation.md
  docs/architecture/tenant-status.md
  docs/architecture/tenant-deletion.md
  docs/product/developer-experience.md docs/product/tenant-platform.md
  docs/adr/README.md docs/roadmap.md
)

for path in "${required_dirs[@]}"; do
  [[ -d "$path" ]] || fail "missing directory: $path"
done
for path in "${required_files[@]}"; do
  [[ -f "$path" ]] || fail "missing file: $path"
done

if find operator/api -type f -name '*_types.go' ! -path 'operator/api/v1alpha1/tenant_types.go' -print -quit | grep -q .; then
  fail 'unexpected additional API type; Stage 1 defines Tenant only'
fi
if [[ "$(find operator/config/crd/bases -type f -name '*.yaml' | wc -l)" -ne 1 ]]; then
  fail 'Stage 1 must contain exactly one generated CRD'
fi
if git grep -nE 'tenant\.platform\.example\.io/finalizer|Owns\(&.*Namespace|NewWebhookManagedBy|RequeueAfter' -- operator ':!operator/AGENTS.md'; then
  fail 'Stage 3 forbids finalizers, garbage-collection ownership, webhooks, and periodic requeues'
fi
if find apps/platform-api -type f -name '*.go' -print -quit | grep -q .; then
  fail 'unexpected Platform API implementation'
fi
if find apps/web -type f \( -name 'package.json' -o -name '*.tsx' -o -name '*.jsx' \) -print -quit | grep -q .; then
  fail 'unexpected React or Next.js implementation'
fi
if find gitops -type f \( -name '*.yaml' -o -name '*.yml' \) -print -quit | grep -q .; then
  fail 'unexpected Tenant desired-state YAML'
fi

if git grep -nEI '(BEGIN (RSA|OPENSSH|EC|DSA) PRIVATE KEY|AKIA[0-9A-Z]{16}|gh[pousr]_[A-Za-z0-9]{30,}|xox[baprs]-[A-Za-z0-9-]{10,})' -- . \
  ':(exclude)scripts/validation/validate-repository.sh'; then
  fail 'possible committed secret detected'
fi

(cd operator && go mod verify)
./scripts/validation/validate-tenant-controller.sh
./scripts/validation/validate-namespace-controller.sh
./scripts/validation/validate-resource-policy.sh
./scripts/validation/validate-access-control.sh
./scripts/validation/validate-network-policy.sh
./scripts/validation/validate-tenant-status.sh
./scripts/validation/validate-deletion-lifecycle.sh
printf 'Stage 0-8 repository boundaries and module validation passed.\n'
