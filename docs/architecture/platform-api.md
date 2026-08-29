# Platform API architecture

Dependency failures are translated at adapter/API boundaries and mutations
remain fail-closed when their required request audit cannot be persisted. Retry,
partial-side-effect, observer, and destructive-read semantics are catalogued in
[resilience](resilience.md). The local portal demo does not run or replace this
service.

## Intent boundary

The Go Platform API is the product and authorization boundary between the
developer portal and Kubernetes:

```text
browser → same-origin Next.js proxy → /api/v1 → authn/authz → Tenant service
                                                    ↓
                                      cached typed Kubernetes client
                                                    ↓
                                     platform.example.io/v1alpha1 Tenant
                                                    ↓
                                           Tenant controller
```

The API accepts Tenant intent, never Namespace, quota, RBAC, NetworkPolicy,
finalizer, arbitrary metadata, status, or manifest operations. The controller
remains the sole owner of derived Kubernetes resources. The Next.js proxy keeps
the backend address and development identity settings out of browser bundles;
it is also the future session-to-API authentication handoff.

## Service lifecycle and Kubernetes adapter

Configuration is validated before listening. Kubernetes configuration is
either in-cluster identity or the explicitly configured
`PLATFORM_API_KUBECONFIG`; there is no credential fallback. `/healthz` reports
process health, while `/readyz` calls Kubernetes readiness. The server has body,
header, request, response, idle, and shutdown bounds, propagates cancellation,
and shuts down on SIGINT/SIGTERM.

Reads use a controller-runtime informer cache synchronized before the listener
starts; writes use the typed client against the API server. List filtering,
facets, deterministic sort, and pagination operate on that shared in-process
snapshot, so the API does not perform one Kubernetes call per Tenant and the
browser never downloads the full inventory. This is a design for thousands of
Tenants, not Stage 23 scale proof. A future benchmark may justify additional
indexes or a dedicated read model without changing the HTTP contract.

## Consistency and lifecycle safety

Create requires an `Idempotency-Key`. The service stores a SHA-256 digest of
the key and normalized intent on the created Tenant; the key itself is not
stored. A retry returning the same name is accepted only when the digest
matches. This makes behavior durable across process restarts while the Tenant
exists. Deleted-request replay is intentionally not claimed.

Updates accept only profiles and deletion policy, re-read the Tenant, compare
`expectedGeneration`, and issue an update carrying Kubernetes
`resourceVersion`. Team and environment are absent from the update DTO and CEL
admission remains authoritative. Kubernetes conflicts become HTTP 409.

Retain removal sends a UID-preconditioned delete and leaves finalizer behavior
to the existing controller. Destructive removal additionally requires both
`tenant:delete-request` and `tenant:delete-approve`, exact UID and name
confirmation, patches `platform.example.io/deletion-approved-uid`, re-reads the
object, verifies that the same UID remains, and then deletes with a UID
precondition. The webhook and controller still enforce fresh ownership
preflight and Namespace-last cleanup.

## Authentication and authorization

`Authenticator`, `Principal`, and `Authorizer` are explicit interfaces.
Default `AUTH_MODE=deny` returns authentication-required and grants nothing.
Only `AUTH_MODE=development` enables deterministic development headers and
logs a warning. Development callers are developers unless explicitly assigned
`platform-admin`; approval and health authority are therefore never implicit.
Enterprise OIDC, groups, session cookies, and organizational approval policy
remain Stage 21.

If future authentication uses cookies at the Next.js origin, the proxy must add
same-site and CSRF defenses appropriate to its mutation model. If bearer tokens
are used, CORS and token audience rules apply instead. Stage 12.6 deliberately
does not add a cookie or pretend CSRF is solved.

## Operations and security

JSON logs contain request ID, route template, method, status, and duration; the
service never logs authorization headers, credentials, or request bodies. No
API metrics are introduced in this stage, avoiding duplicate controller
metrics and unbounded labels. A future standard HTTP collector may use only
route, method, status class, and result category.

The deployed ServiceAccount can only get/list/watch/create/update/patch/delete
`tenants.platform.example.io`. It cannot touch status, finalizers, child
resources, Secrets, or RBAC. The service is ClusterIP-only, non-root,
capability-free, read-only-root, RuntimeDefault-seccomp, resource-bounded, and
network-isolated to same-namespace ingress plus TCP/443 egress needed for the
Kubernetes API. No kubeconfig or Secret is committed.

Activity truthfully reports that durable history is unavailable until Stage
17. Platform health exposes a provider boundary and an unavailable response;
the browser never queries Prometheus. Multi-cluster placement is not modeled.
# Stage 14 production mutation boundary

Production starts only with `TENANT_WRITE_MODE=gitops`, a configured separate
repository, and a server-side token file. Create/update/spec-policy operations
produce deterministic GitHub Pull Requests and return `202`; there is no fallback
to direct Kubernetes mutation. `TENANT_WRITE_MODE=direct` requires development
authentication and the separate broader-RBAC overlay.

Observed list/detail state remains cache-backed Kubernetes truth. Production RBAC
is Tenant get/list/watch plus patch solely for exact-UID destructive approval.
See [GitOps architecture](gitops.md).

# Stage 17 durable history boundary

Production mutations require an EventStore audit append before side effects.
PostgreSQL failure blocks mutation while read-only API availability remains tied
to Kubernetes readiness. Activity uses an application service over EventStore;
SQL is confined to the adapter. The synchronized Tenant cache also feeds an
independent bounded lifecycle observer. See [audit and events](audit-and-events.md).
