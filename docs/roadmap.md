# Roadmap

- [x] Stage 0 — Architecture and Repository Foundation
- [x] Stage 1 — Tenant API / CRD
- [x] Stage 2 — Basic Reconciliation Controller
- [x] Stage 3 — Namespace Reconciliation
- [x] Stage 4 — ResourceQuota and LimitRange
- [x] Stage 5 — Group-Based Access and RBAC
- [x] Stage 6 — NetworkPolicy Profiles
- [x] Stage 7 — Status and Conditions
- [x] Stage 8 — Finalizers and Deletion Lifecycle
- [x] Stage 9 — Drift Recovery and Idempotency Hardening
- [x] Stage 10 — Validation and Defaulting Webhooks
- [x] Stage 11 — Multi-Tenancy Security Hardening
- [x] Stage 12 — Controller Metrics and Observability
- [x] Stage 12.5 — Mock-Backed Developer Portal
- [x] Stage 12.6 — Go Platform API & Portal Integration (inserted milestone)
- [x] Stage 13 — Leader Election and HA
- [x] Stage 14 — GitOps Integration
- [x] Stage 15 — SATISFIED EARLY by the Stage 12.6 Go Platform API
- [x] Stage 16 — SATISFIED EARLY by the Stage 12.5 portal and Stage 12.6 integration
- [x] Stage 17 — Durable Audit and Platform Events
- [x] Stage 18 — Failure Injection, Resilience & Infrastructure-Free Demo Mode
- [ ] Stage 19 — Live Kubernetes Acceptance
- [ ] Stage 20 — Portfolio and Demo Hardening

Stage 1 deliberately fixes scope, identity, naming guidance, fields, validation,
defaults, status, and compatibility for the first Tenant Kubernetes API. Stage
2 adds the observation-only Tenant reconciliation loop. Stage 3 is the first
stage to reconcile a Namespace. Stage 4 is the first stage authorized to add
ResourceQuota or LimitRange policy. Stage 5 translates access profiles into
group-based Kubernetes RBAC. Workload ServiceAccounts remain deferred until an
application/workload identity model exists. Stage 6 adds the fixed Tenant
NetworkPolicy set; Stage 7 is the first stage authorized to write status.
Stages 8–12 add guarded deletion, reconciliation hardening, admission,
multi-tenancy security, and controller observability. Stage 12.5 establishes
the portal product and typed client boundaries against deterministic mock data;
it does not replace the GitOps and Platform API work planned for Stages 14–16.
