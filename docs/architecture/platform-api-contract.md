# Platform API contract

The normative machine-readable contract is
`apps/platform-api/openapi/platform-api-v1.yaml`. CI checks its routes and
enums against the TypeScript domain contract; Go HTTP and adapter tests verify
behavior. Public DTOs are developer-facing and do not embed Kubernetes objects.

## Routes

| Method | Route | Platform action | Result |
| --- | --- | --- | --- |
| GET | `/healthz` | public | process health |
| GET | `/readyz` | public | Kubernetes-dependent readiness |
| GET | `/api/v1/viewer` | authenticated | UI capabilities |
| GET | `/api/v1/tenants` | `tenant:list` | filtered page and facets |
| GET | `/api/v1/tenants/{name}` | `tenant:read` | intent and normalized status |
| POST | `/api/v1/tenants` | `tenant:create` | typed Tenant creation |
| PATCH | `/api/v1/tenants/{name}` | `tenant:update` | optimistic intent update |
| POST | `/api/v1/tenants/{name}/deletion-requests` | `tenant:delete-request`, and `tenant:delete-approve` for destructive cleanup | UID-safe removal |
| GET | `/api/v1/profiles` | `profile:read` | fixed profile catalog |
| GET | `/api/v1/activity` | `activity:read` | typed Stage 17 capability limitation |
| GET | `/api/v1/platform-health` | `platform-health:read` | typed provider-unavailable boundary |

List accepts search, exact team/environment, repeated phase/profile filters, a
1–100 page size, an opaque cursor, and deterministic field/direction sorting.
The versioned base64url cursor contains only offset and a query fingerprint; it
is rejected if malformed or replayed against another query. It never exposes a
Kubernetes continue token or secret.

Create accepts exactly `intent` and requires `Idempotency-Key`. Update accepts
only mutable resource/network/access profiles and deletion policy plus
`expectedGeneration`. Delete accepts the expected UID and current policy;
destructive cleanup also carries exact UID and Tenant-name confirmation. The
frontend never sends annotations, finalizers, status, owner references, raw
metadata, manifests, or child-resource operations.

Tenant detail contains name/ID, UID, owner team, environment, profiles,
deletion policy, phase, readiness, namespace presentation, generations, and
normalized conditions. Conditions expose type, `True|False|Unknown`, reason,
safe explanation, observed generation, and last transition time. They are not
raw `metav1.Condition` JSON.

Errors use `{code,message,requestId,fieldErrors?,details?}`. Supported stable
codes are `validation_error`, `not_found`, `conflict`, `ownership_conflict`,
`forbidden`, `deletion_approval_required`, `deletion_blocked`,
`dependency_unavailable`, and `internal_error`; only codes reached by current
behavior are emitted. Kubernetes messages, stack traces, credentials, and raw
objects are never returned.
# Asynchronous GitOps mutations

Create, update, and deletion requests return `202 Accepted` with a
`TenantMutationResponse`. Its change state is proposed, awaiting-merge, merged,
rejected, synchronizing, reconciled, or failed. Update and delete accept
`expectedDesiredRevision` for Git SHA concurrency and all mutations require an
`Idempotency-Key`. A PR merge is not runtime readiness; GET remains authoritative.

# Durable Activity contract

`GET /api/v1/activity` supports Tenant, team, environment, category, event type,
RFC3339 time, page-size, and opaque cursor filters. Pages are sequence-keyset
ordered and bounded at 100. `activity:read` grants scoped presentation;
`audit:read` additionally reveals safe actor/request/operation correlation.
Database errors use the existing `dependency_unavailable` envelope.
