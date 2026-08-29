# Operator high availability

## Verified controller-runtime model

The operator uses controller-runtime v0.23.3 and client-go v0.35.0. Inspection
of those exact dependency sources establishes the following contract:

- the default and explicitly selected resource lock is a
  `coordination.k8s.io/v1` Lease;
- controller-runtime defaults are a 15-second lease duration, 10-second renew
  deadline, and 2-second retry period; Stage 13 does not override them;
- controllers normally return `NeedLeaderElection() == true`, while caches,
  webhook servers, metrics servers, and ordinary health HTTP servers do not;
- all replicas therefore initialize caches and serve webhooks, metrics,
  `/healthz`, and `/readyz`; only the elected replica starts Tenant controllers;
- losing a held Lease reports `leader election lost`, skips graceful shutdown
  for safety, and causes `Manager.Start` to return an error so the process exits;
- client-go logs acquisition attempts, successful acquisition, renewal failure,
  and emits standard leader-election Events without a custom retry loop.

The invariant `15s > 10s > 2s` leaves API-latency margin. These are defaults,
not measured failover objectives. `LeaderElectionReleaseOnCancel` remains false:
controller-runtime says early release is safe only when the binary exits
immediately after cancellation, but this manager deliberately drains runnables,
including webhooks and HTTP servers. Planned termination therefore waits for
normal Lease expiry/transfer rather than risking overlapping leadership.

## Deployment and election

Three identical manager replicas compete for the Lease
`tenant-controller.platform.example.io` in the explicit `operator-system`
namespace. One leader reconciles Tenants; two followers are warm admission,
probe, metrics, and cache-serving processes. Followers are healthy by design,
and neither health nor readiness uses leadership as a condition.

The Deployment uses `RollingUpdate`, `maxUnavailable: 1`, and `maxSurge: 1`.
A `minAvailable: 2` PodDisruptionBudget limits concurrent voluntary disruption.
It does not prevent node failure, eviction caused by resource pressure, AZ
failure, or other involuntary termination. The 40-second Pod termination grace
covers controller-runtime's 30-second default graceful shutdown window; no
arbitrary preStop sleep is used.

Soft topology-spread constraints score both `kubernetes.io/hostname` and
`topology.kubernetes.io/zone`. They encourage node and zone diversity but use
`ScheduleAnyway`, preserving deployability on single-node or single-zone
development clusters. Actual multi-node or multi-AZ availability depends on
real schedulable infrastructure and remains unproved.

## Webhook availability and certificates

The webhook server is explicitly a non-leader runnable in v0.23.3. The existing
ClusterIP Service selects the common manager labels, so every ready replica is
an endpoint regardless of election state. There remains one DELETE-only,
fail-closed ValidatingWebhookConfiguration.

All replicas mount the same cert-manager-managed
`webhook-server-cert` Secret read-only. The certificate SANs remain the shared
Service DNS names. There are no per-replica webhook identities, configurations,
or certificates. Three replicas, readiness, rolling-update limits, and the PDB
make normal upgrade interruption less likely; zero downtime is not claimed
without live testing.

## Failure behavior

- Deleting or crashing the leader stops its reconciliation. A follower may
  acquire the Lease after Kubernetes observes it as available.
- Loss of the leader's node has the same Lease-expiry dependency and is not
  prevented by the PDB.
- Temporary API unavailability may prevent renewal. After the renew deadline,
  the old leader stops and exits; takeover requires API availability.
- A follower that acquires leadership starts the existing controller runnable.
- A restarted old leader receives a new hostname/UUID election identity and
  returns as a follower unless it later acquires the same Lease.

These properties prevent two active reconcilers under normal Kubernetes Lease
and API consistency guarantees. They do not defend against arbitrary
control-plane consistency failure. A leader transition can replay work; Stage
9 deterministic desired state, ownership checks, AlreadyExists handling,
resourceVersion concurrency, uncached destructive preflight, UID preconditions,
and zero-write convergence make replay safe. No leader checks or transition
mutations are added to `Reconcile`.

## Privilege, observability, and limitations

The namespaced election Role now grants Lease `get`, `create`, and `update`, plus
the existing Event `create` and `patch` used by client-go election Events. It no
longer grants ConfigMap, list, watch, patch, or delete authority for election.
Tenant and child-resource ClusterRole permissions are unchanged.

Prometheus may scrape every manager replica. Existing recording and alert rules
already aggregate counter rates with `sum`; histogram quantiles aggregate
buckets with `sum by (le)`. Per-process panic series may alert independently.
No custom leader metric or unbounded business label was added: operators can
inspect the Lease and standard controller-runtime/client-go logs and metrics.

Stage 13 validates dependency semantics, source configuration, RBAC, and
rendered manifests offline. It does not measure failover, prove disruption or
upgrade survival, run chaos, or establish multi-node/multi-AZ availability.
Those require Stage 18 resilience and Stage 19 live acceptance.
