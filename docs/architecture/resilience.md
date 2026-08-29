# Resilience and deterministic failure model

Stage 18 injects faults only through existing adapters and test fakes. There is no failure-injection HTTP endpoint, controller flag, Tenant field, webhook behavior, or production fallback to demo data. Live partitions and failover measurements are deferred to Stage 19.

| Operation | Injected failure | API / worker behavior | Retry and idempotency | User-visible and event behavior |
| --- | --- | --- | --- | --- |
| Any mutation | EventStore unavailable before request audit | `dependency_unavailable`; no Git/Kubernetes write | caller retries same key | no success claimed; required audit is fail-closed |
| GitOps mutation | provider refused, timed out, or rate limited | stable safe dependency error; provider body/token hidden | caller retries same key; deterministic branch and PR lookup reuse work | requested audit remains; failure outcome is truthful |
| Git branch/file write | expected manifest SHA stale | `conflict`; newer manifest is untouched | refresh revision, then make a deliberate retry | no blind overwrite or successful change event |
| Git branch created / commit made | PR response lost or PR creation interrupted | request fails | deterministic branch, content, and PR discovery prevent duplicate logical work | retry resumes the same change |
| External side effect complete | outcome append unavailable | explicit repair-with-same-key error | provider idempotency reuses the logical change; event dedupe keys repair history | no duplicate durable audit/change transition |
| Tenant list/detail | informer/cache lag | eventual consistency is accepted | normal refresh | displayed observation may lag briefly |
| Destructive approval | missing/wrong/stale UID, live read unavailable, or recreated name | fail closed; no desired-state removal | never blindly retry approval; refresh and approve the exact live UID | deletion approval required/conflict/dependency error |
| Kubernetes adapter | refused, timeout, invalid/admission response | stable not-found/conflict/forbidden/validation/dependency semantics at HTTP boundary | no blanket mutation retry | raw Kubernetes Status is not the primary UX |
| Lifecycle observer | EventStore outage | controller and request serving are unaffected | one bounded worker makes at most three cancellable attempts; replay dedupes by observation identity | history catches up without blocking reconciliation |
| GitOps observer | provider or EventStore outage | no terminal state fabricated | bounded periodic polling; completed changes leave the unresolved set; transition keys dedupe replay | pending state remains truthful |
| Authorization | denied | `forbidden`; no mutation | no automatic retry | permission-aware portal explains unavailable actions |
| Ownership | foreign managed resource | controller preserves it and reports Degraded/OwnershipConflict | ordinary reconcile can recover after ownership is resolved | capability and Activity describe the conflict |

## Timeouts, retries, and concurrency

Platform API request handling is bounded by its request timeout; event queries have a separate shorter bound. GitHub and Kubernetes calls inherit request contexts. PostgreSQL calls are context-bound. Reads may be retried conservatively by their owning loop. Mutations depend on idempotency keys rather than blanket retry middleware. Destructive approval always requires fresh exact-instance confirmation.

The lifecycle observer uses one bounded queue and one worker, not a goroutine per Tenant. The GitOps observer processes a capped unresolved page on a fixed interval and stops polling terminal changes. The controller's Stage 13 concurrency and leader-election settings are unchanged.

No circuit breaker was introduced: bounded request contexts, safe error propagation, deterministic idempotency, capped observer work, and bounded retry/backoff cover the demonstrated failure modes without adding cross-request state. No new bulkhead or production concurrency tuning was introduced; Stage 23 owns scale tuning.

## Durability boundary

Request audit is required before create, update, retirement, or destructive approval and can block those mutations. Lifecycle observation happens after runtime changes and must never block the Tenant controller. Production restart recovery relies on Git, EventStore dedupe keys, and idempotent provider discovery—not process-local memory. Demo memory is explicitly exempt and never participates in production recovery.

Tests use fake stores/readers/providers and local HTTP servers. They require no internet, live Kubernetes, GitHub, Argo CD, PostgreSQL, or cloud resources. Stage 19 remains responsible for live Kubernetes acceptance and measured leader loss or network disruption.
