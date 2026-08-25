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
  docs/architecture/overview.md docs/architecture/security.md
  docs/architecture/testing.md docs/architecture/toolchain.md
  docs/product/developer-experience.md docs/product/tenant-platform.md
  docs/adr/README.md docs/roadmap.md
)

for path in "${required_dirs[@]}"; do
  [[ -d "$path" ]] || fail "missing directory: $path"
done
for path in "${required_files[@]}"; do
  [[ -f "$path" ]] || fail "missing file: $path"
done

[[ ! -d operator/api ]] || fail 'unexpected operator API directory; Stage 1 has not started'
[[ ! -d operator/config/crd ]] || fail 'unexpected CRD configuration; Stage 1 has not started'
[[ ! -d operator/internal/controller ]] || fail 'unexpected controller implementation; Stage 2 has not started'

if find operator -type f \( -name '*_types.go' -o -name '*_controller.go' \) -print -quit | grep -q .; then
  fail 'unexpected API type or controller Go source'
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
printf 'Stage 0 repository validation passed.\n'

