## Tenant intent change

- Tenant:
- Environment:
- Operation: create / update / delete
- Deletion policy reviewed: yes / not applicable

## Review

- [ ] Only `Tenant` resources are changed under `tenants/environments/`.
- [ ] No credentials, runtime metadata, status, finalizers, or approval annotations are present.
- [ ] Destructive removal follows the live exact-UID approval workflow.
