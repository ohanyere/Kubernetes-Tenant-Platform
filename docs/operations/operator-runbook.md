# Tenant Operator runbook

## Reconciliation errors

Start with the error ratio, then split `tenant_platform_reconcile_failures_total` by `component` and `reason`. Search controller logs for the same fields to identify the Tenant, inspect its `status.conditions`, and inspect the deterministic child resource. Correct the ownership, drift, invalid profile, or API problem and watch normal reconciliation converge. Do not infer an individual Tenant from metrics.

## Ownership conflicts

An ownership conflict can indicate a manually created collision, retained stale resource, wrong Tenant UID annotation, or corrupted platform state. Confirm the resource's managed-by, Tenant-name, and Tenant-UID metadata against the current Tenant. Never adopt or delete a conflicting object without establishing ownership. A future proposal to add Tenant name to a metric must be rejected unless it demonstrates a genuinely bounded cardinality plan; identity belongs in status and logs.

## High reconciliation latency

Correlate p95/p99 latency with workqueue depth, retries, active workers, Kubernetes API errors, and process CPU/memory. Determine whether latency is API-server pressure, repeated drift, or a slow deletion lifecycle. The Stage 12 thresholds are provisional; do not tune concurrency or rate limiters as an incident shortcut without Stage 13/23 analysis.

## Panic

Treat any panic as serious. Capture the controller stack trace and version, identify the reconciliation context from adjacent structured logs, preserve the triggering object metadata without logging secrets, and reproduce with a focused test. Controller-runtime supplies the panic metric; no custom duplicate exists.

## Webhook DELETE rejection

Use `tenant_platform_admission_rejections_total{reason=...}` to distinguish missing approval from invalid policy, then use admission/controller logs and `Tenant.status`. For destructive deletion, approval must be bound to the current Tenant UID. The validator remains side-effect-free except for its in-process counter and performs no Kubernetes API call.

Production commands normally use `kubectl` to inspect the Tenant, child objects, and controller logs. The Stage 12 development host's kubectl client is unresolved, so these procedures were documented but not executed against a live cluster.
