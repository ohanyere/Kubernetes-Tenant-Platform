# Developer portal product architecture

## Product principles and personas

The portal starts with developer intent and explains platform decisions. It hides Kubernetes primitives by default, uses safe defaults, progressively discloses controller detail, and never treats status color as the only signal.

The primary persona is a **developer** requesting and diagnosing environments owned by their team. A **team lead** can change profile intent and safely retire team environments. A **platform administrator** can additionally inspect aggregate control-plane health and advanced platform detail. These are UI capabilities supplied by a Stage 12.5 mock; real identity and authorization are future Platform API responsibilities.

Major intents are: request an environment, find scoped environments, understand readiness, resolve actionable failures, change mutable profiles, and safely retire a Tenant. Developers request capacity, connectivity, access, and retirement behavior—not Namespaces, quotas, role bindings, NetworkPolicies, or Pod Security labels.

## Information architecture

- Overview answers what the viewer owns and what needs attention.
- Tenants provides URL-addressable search, filters, sort, and cursor pagination.
- Create Tenant captures current CRD intent and reviews platform-managed work.
- Tenant detail explains request, capability readiness, failures, changes, and exact-instance deletion safety.
- Profiles documents supported choices without making YAML the primary format.
- Activity establishes a future event contract while labeling mock provenance.
- Platform Health presents aggregate Stage 12 concepts without Tenant labels.

The compact desktop-first shell remains usable on smaller screens. Semantic headings, labels, focus rings, text status, native form controls, and modal dialog semantics establish the accessibility baseline.

## Scale assumptions

The product targets 1,000+ engineers and eventually thousands of Tenants. The client sends search, exact filters, cursor, page size, and sort to the platform; it never requires all records in browser memory. Filters persist in URL query state for sharing and navigation. The mock has enough varied records to exercise all phases, profiles, teams, environments, ownership conflict, retry, and deletion states without pretending that a small in-memory dataset is the production retrieval strategy.

## Current and future capability boundary

Current request fields exactly mirror `Tenant.spec`: `owner.team`, `environment`, `resourceProfile`, `networkProfile`, `accessProfile`, and `deletionPolicy`. Current phases and readiness conditions are rendered as human explanations. Presentation-only fields such as attention guidance and a future optional placement label are not added to the CRD.

OIDC, backend authorization, real activity/audit data, the Go Platform API, and multi-cluster placement are future work. No fake controls claim those features work. Routes use a stable Tenant identity rather than embedding a cluster in the URL, and presentation scope can gain placement metadata without rewriting pages. The browser contains no Kubernetes credentials and never calls Kubernetes, Prometheus, or cloud APIs.
