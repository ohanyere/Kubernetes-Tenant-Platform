# Developer portal product architecture

The portal has two explicit client modes. `http` is the default and preserves
browser → same-origin proxy → Platform API. `mock` is activated by
`npm run dev:mock` and supplies deterministic process-local state through the
same `PlatformClient`; it never activates implicitly. See the
[local demo guide](../development/local-demo.md).

## Product principles and personas

The portal starts with developer intent and explains platform decisions. It hides Kubernetes primitives by default, uses safe defaults, progressively discloses controller detail, and never treats status color as the only signal.

The primary persona is a **developer** requesting and diagnosing environments owned by their team. A **team lead** can change profile intent and safely retire team environments. A **platform administrator** can additionally approve destructive cleanup and inspect advanced platform detail. Capabilities come from the Platform API; backend authorization is authoritative. Enterprise identity mapping remains Stage 21.

Major intents are: request an environment, find scoped environments, understand readiness, resolve actionable failures, change mutable profiles, and safely retire a Tenant. Developers request capacity, connectivity, access, and retirement behavior—not Namespaces, quotas, role bindings, NetworkPolicies, or Pod Security labels.

## Information architecture

- Overview answers what the viewer owns and what needs attention.
- Tenants provides URL-addressable search, filters, sort, and cursor pagination.
- Create Tenant captures current CRD intent and reviews platform-managed work.
- Tenant detail explains request, capability readiness, failures, changes, and exact-instance deletion safety.
- Profiles documents supported choices without making YAML the primary format.
- Activity reports its truthful Stage 17 capability limitation.
- Platform Health uses an API provider boundary and never exposes Prometheus to the browser.

The compact desktop-first shell remains usable on smaller screens. Semantic headings, labels, focus rings, text status, native form controls, and modal dialog semantics establish the accessibility baseline.

## Scale assumptions

The product targets 1,000+ engineers and eventually thousands of Tenants. The client sends search, exact filters, cursor, page size, and sort to the API; it never requires all records in browser memory. Filters persist in URL query state. The API filters a synchronized informer snapshot and returns one bounded page. Stage 23 must still validate throughput, memory, pagination stability under churn, and cache recovery.

## Current and future capability boundary

Current request fields exactly mirror `Tenant.spec`: `owner.team`, `environment`, `resourceProfile`, `networkProfile`, `accessProfile`, and `deletionPolicy`. Current phases and readiness conditions are rendered as human explanations. Presentation-only fields such as attention guidance and a future optional placement label are not added to the CRD.

Normal operation uses `HttpPlatformClient`. Server rendering calls the configured `PLATFORM_API_URL`; browser mutations use the same-origin `/api/platform` Next.js proxy, which forwards only safe headers and keeps backend configuration and development identity server-side. `MockPlatformClient` remains for deterministic tests and examples only. Fetches have cancellation and a ten-second timeout; mutations are not automatically retried, while create supplies an explicit idempotency key.

OIDC, durable activity/audit data, live Prometheus-backed health, CSRF controls for a future cookie session, and multi-cluster placement remain future work. Routes use stable Tenant identity rather than embedding a cluster. Source validation proves the browser contains no Kubernetes, Prometheus, or cloud client, and the API manifests contain no browser-visible credentials.
# GitOps interaction

The portal presents requests as awaiting approval, merged/synchronizing, or
rejected instead of implying synchronous creation. Advanced responses may link
to the PR or commit, but React still calls only `PlatformClient` through the
same-origin proxy. Browser code has no GitHub, Argo CD, or Kubernetes client.

# Durable Activity

Activity and Tenant recent activity now use the real EventStore-backed
PlatformClient endpoint. Human summaries replace raw JSON. Empty and unavailable
states remain product-safe, while authorized advanced detail may show event,
request, operation, and GitOps references. The browser never accesses PostgreSQL.
