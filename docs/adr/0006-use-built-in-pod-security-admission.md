# ADR 0006: Use built-in Pod Security Admission first

## Context

Shared Tenant Namespaces need a workload privilege baseline. Kubernetes 1.35
already provides stable Pod Security Admission and the standardized Restricted
Pod Security Standard.

## Decision

Enforce Restricted PSS v1.35 on every ordinary Tenant Namespace, with Restricted
`latest` warn and audit labels. Do not add Kyverno, Gatekeeper, OPA,
ValidatingAdmissionPolicy, a custom Pod webhook, or a privileged Tenant profile.

## Consequences

PSA is built into Kubernetes, needs no new controller/webhook dependency or
policy CRD, and has simple namespace-level enforcement. It cannot express every
organization-specific rule, and privileged exceptions require a separate,
deliberate placement/security architecture. A later guardrail stage may evaluate
another engine only for requirements PSA cannot satisfy.
