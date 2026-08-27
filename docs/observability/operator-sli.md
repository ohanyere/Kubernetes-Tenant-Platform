# Tenant Operator candidate SLIs

These are operational indicators, not contractual SLOs:

- reconciliation error ratio: error rate divided by total reconciliation rate over 10 minutes;
- p95 and p99 reconciliation latency from `controller_runtime_reconcile_time_seconds`;
- recent controller panic count;
- ownership-conflict rate by bounded component;
- successful Kubernetes mutation rate by resource kind and operation;
- workqueue depth, additions, retries, queue duration, and work duration;
- active workers compared with controller-runtime's configured maximum.

Initial alert defaults are a sustained error ratio above 5% for 10 minutes, p99 latency above 5 seconds for 15 minutes, any panic in 10 minutes, and ownership conflicts above 0.01/second for 15 minutes. These are conservative starting points. Stage 23 scale tests must establish normal distributions and calibrate objectives and paging policy.

Deletion approval waits are Tenant lifecycle state, not a control-plane outage. Per-Tenant readiness and degradation remain in `Tenant.status`; they must not become identity-labelled metric series or restart-sensitive aggregate gauges.
