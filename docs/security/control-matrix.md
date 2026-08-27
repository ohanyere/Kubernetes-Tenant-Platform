# Multi-tenancy security control matrix

| Threat | Current control or status |
| --- | --- |
| Cross-namespace Kubernetes API modification | Namespace-scoped team-group RBAC with explicit allow-lists |
| Resource exhaustion | ResourceQuota for CPU/memory requests, limits, and Pods; LimitRange defaults |
| Cross-Tenant network lateral movement | Default-deny NetworkPolicy plus narrowly resolved profiles |
| Privileged Pod or host access | Pod Security Admission Restricted, enforced at v1.35 |
| RBAC privilege escalation | No wildcard, bind, escalate, or impersonate permissions |
| Secret exposure | Secrets excluded from all Tenant developer profiles |
| Tenant policy tampering | Developers cannot mutate Namespace, RBAC, quota, limits, or NetworkPolicy |
| Unsafe Tenant destruction | Retain default, UID approval, DELETE webhook, finalizer, and ownership preflight |
| Stale destructive state | Uncached APIReader preflight and UID delete preconditions |
| Webhook outage or omission | DELETE fails closed when installed; controller repeats approval check |
| Container, runtime, kernel, or node escape | Not fully solved; future runtime/node/cluster isolation |
| DNS metadata visibility | Known shared-DNS limitation; future evaluation |
| API-object count exhaustion | Not comprehensively quota-bound; future scale-policy work |
| Workload API/cloud identity abuse | ServiceAccount/token design pending |
| Operator supply-chain compromise | Signing, SBOM, and vulnerability policy pending |
