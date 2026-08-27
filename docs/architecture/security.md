# Security architecture

Stage 0 establishes boundaries, not an authentication implementation.

- Browsers never receive Kubernetes administrator credentials or kubeconfigs.
- Normal self-service does not accept arbitrary Kubernetes YAML. Governed Tenant
  profiles constrain capabilities.
- The operator receives only the exact RBAC required to reconcile supported
  resources; wildcard permissions are prohibited.
- Cross-tenant isolation is an explicit design responsibility spanning namespace,
  network, RBAC, quota, workload, and platform-service boundaries.
- Namespace creation is cluster-scoped and sensitive.
- Platform API authentication and authorization arrive later. Privileged Tenant
  operations require stronger authorization than standard self-service.
- Git review, Kubernetes events, structured logs, and future audit facilities
  form the intended evidence trail.

Threat modeling and concrete identity mappings are required before production
authorization or elevated operations are implemented.

Stage 10's UID-bound delete approval is lifecycle intent, not complete
authorization. It proves destructive deletion was prepared for this exact
Tenant instance, but it does not prove the caller is organizationally authorized
to approve production deletion. Anyone granted metadata authority capable of
writing the annotation remains inside this trust boundary. A future Platform API
and enterprise authorization design must constrain who may approve and request
destructive deletion.
