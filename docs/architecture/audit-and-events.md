# Durable audit and platform events

The event store is append-oriented product history, not an event-sourced control
plane. Git remains desired `Tenant.spec`; Kubernetes remains runtime/status;
the event store records history; and the controller owns generated resources.

Audit events answer who requested or approved an action. Lifecycle events answer
what subsequently changed. GitOps events record truthful provider states. The
platform does not record ordinary reads, reconciler retries, cache refreshes, or
Prometheus scrapes.

## Envelope and taxonomy

Version 1 records a global event ID and monotonic database sequence, category,
bounded event type, occurrence and recording times, source/outcome, Tenant name
and UID, team/environment, actor kind and stable principal ID, request ID,
logical operation ID, GitOps change reference, and allowlisted string details.
Human, service, and system actors are supported. Tokens, cookies, JWT bodies,
credentials, raw requests, Kubernetes objects, GitHub responses, DSNs, and
arbitrary Go payloads are forbidden.

Audit types cover create/update/delete requests, destructive approval, and
accepted/failed operations. GitOps types cover proposed, awaiting merge, merged,
rejected, and failed. Lifecycle types cover first observation, phase and
capability transitions, Ready, Degraded, Terminating, and deletion.

Deterministic dedupe keys combine logical operation and event type for mutations,
or Tenant UID, generation, transition type, and semantic transition identity for
lifecycle events. PostgreSQL enforces uniqueness. A mutable checkpoint table is
transactionally updated with lifecycle inserts; historical rows are never
updated or deleted by the application.

## Mutation and observation behavior

After authorization and validation, the API derives an operation ID from the
idempotency key and operation, durably appends the requested audit event, then
performs the GitOps or narrow lifecycle side effect. Initial audit failure fails
closed. Outcome failure is surfaced with instructions to retry the same logical
operation; Stage 14 idempotency discovers the existing change and dedupe repairs
missing history without duplicating the PR.

Destructive approval has its own required audit record before the exact live UID
annotation is patched. The Stage 10 webhook remains the final guardrail.

A separate Platform API cache observer—not the controller—records Tenant state.
First sight emits only `tenant.observed`, never fabricated past transitions.
Later semantic phase, condition status/reason, Ready, Degraded, ownership
conflict, terminating, and deletion changes are recorded. UID-keyed checkpoints
distinguish same-name recreation. A bounded queue isolates informer delivery
from database latency; database uniqueness tolerates watch replay and multiple
API replicas.

A single bounded GitOps observer queries at most 50 unresolved changes every 30
seconds with the provider HTTP timeout. Terminal merged/rejected/failed changes
are no longer polled. It does not fabricate Argo internals: Kubernetes observation
is the evidence that desired state appeared and reconciled.

## Storage, queries, and operations

Production requires `EVENT_STORE_MODE=postgres` and `EVENT_DATABASE_URL` from the
`platform-api-event-database/url` Secret. Startup fails rather than falling back
to memory. Development auth may explicitly select `memory`. PostgreSQL uses ten
open/five idle connections, five-second queries, and 30-minute connection
lifetime. Normal `/readyz` remains Kubernetes-read readiness so safe reads can
continue; mutations fail closed and Platform Health reports event-store state.

Migration `000001` is run explicitly by `/platform-api-migrate` or the hardened
migration Job, never automatically by each API replica. Production PostgreSQL is
a managed dependency; no StatefulSet, HA, backup, replication, or retention
claim is made. Automatic retention is disabled. Future operators must define
privacy, archival, partitioning, and deletion policy explicitly.

Activity is ordered by `sequence DESC`, limited to 100, and paginated with opaque
query-bound keyset cursors. Filters cover Tenant, team, environment, category,
type, and time. Developers see scoped lifecycle presentation and redacted actor
identity; `audit:read` exposes safe identifiers and correlation fields. Raw JSON
and database rows are never returned.

The base NetworkPolicy intentionally does not invent a database CIDR. A
production deployment must add narrowly scoped PostgreSQL egress for its managed
database endpoint. Local developers can run any PostgreSQL 15+ instance, apply
`EVENT_DATABASE_URL=... /platform-api-migrate`, then start the API with
`EVENT_STORE_MODE=postgres`; deterministic tests use memory and require no live
database.
