# Infrastructure-free local demo

Run the current portal against deterministic simulated platform state:

```sh
cd apps/web
npm ci
npm run dev:mock
```

Open <http://localhost:3000>. The header says **Local demo · simulated platform state** so screenshots and walkthroughs cannot be mistaken for a live environment. Restarting the development server resets all in-memory changes.

The demo needs no `PLATFORM_API_URL`, Platform API, Kubernetes, GitHub credentials or repository, Argo CD, PostgreSQL, Prometheus, or cloud account. It selects `DemoPlatformClient` explicitly with `PLATFORM_CLIENT_MODE=mock`; the same pages, forms, product schemas, activity contract, and `PlatformHealth` contract are used in both modes. `DEMO_SCENARIO` accepts `mixed` (default), `healthy`, `gitops-degraded`, `event-store-degraded`, `ownership-conflict`, or `deletion`.

The mixed fixture contains 12 deliberately varied Tenants across development, staging, and production. It covers Pending, Provisioning, Ready, Degraded, and Terminating phases; all current resource, network, access, and deletion profiles; the five current readiness conditions; coherent audit, GitOps, and lifecycle history; and exact-instance destructive deletion approval. Create, mutable profile update, retain retirement, and destructive approval mutate only process-local demo memory.

## Real HTTP mode

Normal `npm run dev` defaults to `PLATFORM_CLIENT_MODE=http`. Its request path remains browser → same-origin Next.js proxy → Go Platform API → GitOps/EventStore/Kubernetes. Set `PLATFORM_API_URL` for that server-side proxy. Missing configuration or unavailable dependencies fail explicitly; HTTP mode never falls back to simulated data.

Demo memory is presentation-only. Production sources of truth remain Git for desired `Tenant.spec`, Kubernetes for runtime/status, and EventStore for durable history.
