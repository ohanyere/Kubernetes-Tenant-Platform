# Pod security

Every ordinary Tenant Namespace uses Kubernetes built-in Pod Security Admission
with the Restricted Pod Security Standard. The controller owns six Namespace
labels:

```yaml
pod-security.kubernetes.io/enforce: restricted
pod-security.kubernetes.io/enforce-version: v1.35
pod-security.kubernetes.io/audit: restricted
pod-security.kubernetes.io/audit-version: latest
pod-security.kubernetes.io/warn: restricted
pod-security.kubernetes.io/warn-version: latest
```

Enforcement is pinned to the project's Kubernetes 1.35 target so an unrelated
cluster upgrade cannot silently change the rejection contract. Warn and audit
track `latest` to expose upgrade-readiness findings before the platform
deliberately advances enforcement. A future version change is a controller
policy rollout; it needs no Tenant API change.

Restricted PSS is expected to reject broad privileged, host-level, unsafe
capability, and privilege-escalation patterns according to Kubernetes' selected
standard. This project does not copy or reimplement that standard in Go.

The labels are present on Namespace creation and repaired after removal or
drift. Namespace ownership is verified first, and unrelated metadata remains.
Because Namespace labels also anchor network trust, developers receive no
Namespace mutation permission.

There is no privileged Tenant option or security-profile field. Workloads that
require host access do not fit the shared boundary; a future exception design
may place them on dedicated nodes, in an isolated cluster, a special
platform-owned Namespace, or a sandboxed runtime without weakening all Tenants.

Static tests prove label intent and convergence, not live admission. Stage 19
must prove compliant Pods and Deployments are admitted; privileged, host-level,
and unsafe privilege-escalation examples are rejected; and warnings/audit
evidence is observable. Pod Security Standards do not solve application
ServiceAccount token automount or workload identity.

PSA requires no custom policy object per Tenant: even 1,000 Tenant Namespaces
use only six labels each, not 1,000 policy CRDs or custom admission policies.
This is a bounded design property, not a measured performance result.
