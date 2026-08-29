# Architecture decision records

ADRs preserve consequential decisions and their tradeoffs. Each record contains
Status, Context, Decision, and Consequences. Accepted decisions may be superseded
by a later ADR; history is not rewritten.

| ADR | Decision |
| --- | --- |
| [0001](0001-monorepo-boundaries.md) | Monorepo boundaries |
| [0002](0002-tenant-abstraction.md) | Tenant abstraction and developer intent |
| [0003](0003-default-tenancy-model.md) | Team/environment default tenancy model |
| [0004](0004-gitops-write-path.md) | GitOps as eventual production write path |
| [0005](0005-control-plane-separation.md) | Portal, API, and operator separation |
| [0006](0006-use-built-in-pod-security-admission.md) | Built-in Pod Security Admission before a third-party engine |
| [0007](0007-lease-leader-election.md) | Lease-based controller-manager leader election |
| [0008](0008-git-tenant-source-of-truth.md) | Git as the source of truth for Tenant specification |
| [0009](0009-durable-events-outside-tenant.md) | Durable audit and lifecycle events outside the Tenant CRD |
| [0010](0010-resilience-and-demo-boundaries.md) | Keep resilience injection and demo simulation outside production control paths |
