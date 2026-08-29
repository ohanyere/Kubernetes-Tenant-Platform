# Tenant GitOps architecture

Git owns production `Tenant.spec`; Kubernetes owns runtime and `Tenant.status`.
Argo CD reconciles Git into the cluster-scoped Tenant, then the Tenant controller
reconciles Namespace, quota, access, security, and network resources. Application
repositories may own workloads and Services, but never those platform baseline
resources. This prevents split ownership.

```text
Developer -> Portal -> Platform API -> Git branch/PR -> Argo CD -> Tenant.spec
Tenant.spec -> Tenant controller -> Namespace/quota/access/security/network
Kubernetes Tenant.status -> Platform API -> Portal
```

The independently configured repository uses
`tenants/environments/<environment>/<team>/<tenant-name>.yaml`. Deterministic
serialization includes only apiVersion, kind, metadata.name, and spec. Status,
UID, resourceVersion, generation, managedFields, finalizers, destructive
approval, credentials, and Secrets are excluded.

Changes use deterministic `tenant/<operation>/<tenant>/<digest-prefix>` branches
and Pull Requests. Retries discover an existing PR or verify a partially
committed branch before opening the missing PR. Updates validate both live
Kubernetes generation and optional Git manifest SHA; removals validate live UID
and Git SHA. These are separate concurrency domains. Merged means synchronizing,
not Ready; reads remain Kubernetes-backed. Change status is operational context,
not Stage 17 durable audit history.

GitHub is behind a provider interface. Production reads a short-lived GitHub App
installation token from a mounted file; issuance and rotation are an external
credential boundary. Static tokens require development auth. Minimum App
permissions are metadata read, contents read/write, and PR read/write.

A fixed-list ApplicationSet creates three Applications—development, staging,
and production—not one per Tenant. Its AppProject permits only the Tenant GVK.
Self-heal restores spec drift. Automated prune is safe because deletion still
passes existing retain-by-default, webhook, and controller contracts.

Retain removal deletes Git intent and Argo prunes the Tenant; managed resources
remain and a later new UID intentionally conflicts without future adoption.
Destructive removal first converges `deletionPolicy: delete`. An authorized
approver then supplies exact live name and UID; the API directly patches and
strongly verifies the ephemeral approval before proposing Git removal. Argo
prune triggers DELETE, the Stage 10 webhook rechecks UID, and the controller
performs ownership preflight and UID-preconditioned cleanup. Old approval cannot
authorize a replacement.

Validation is offline. No live GitHub repository, branch protection, GitHub App
exchange, Argo sync, prune, or self-heal is claimed for Stage 14.

Stage 17 records proposed, awaiting, merged, rejected, and failed GitOps
transitions in PostgreSQL. That history neither replaces Git desired state nor
claims Argo-specific transitions that were not directly observed.
