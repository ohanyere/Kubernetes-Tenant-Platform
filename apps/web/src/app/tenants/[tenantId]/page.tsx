import { notFound } from "next/navigation";
import { ActivityList } from "@/components/activity-list";
import { Status } from "@/components/status";
import { TenantActions } from "@/components/tenant-actions";
import { profileDefinition } from "@/domain/profiles";
import { platformClient } from "@/platform/platform-client";
const capabilityName = {
  NamespaceReady: "Environment",
  CapacityReady: "Capacity",
  AccessReady: "Team access",
  NetworkReady: "Networking",
  Ready: "Overall readiness",
} as const;
export default async function TenantDetailPage({
  params,
}: {
  params: Promise<{ tenantId: string }>;
}) {
  const { tenantId } = await params;
  let tenant;
  try {
    tenant = await platformClient.getTenant(tenantId);
  } catch {
    notFound();
  }
  const [activity, viewer] = await Promise.all([
    platformClient.listActivity({ tenantId, pageSize: 10 }),
    platformClient.getViewer(),
  ]);
  return (
    <>
      <div className="page-head">
        <div>
          <div className="muted small">
            {tenant.team} / {tenant.environment}
          </div>
          <h1>{tenant.name}</h1>
          <Status value={tenant.phase} />
        </div>
        <TenantActions
          tenant={tenant}
          canEdit={viewer.canEditTenant}
          canDelete={viewer.canDeleteTenant}
        />
      </div>
      {tenant.attention && (
        <div
          className={`notice ${tenant.phase === "Degraded" ? "danger" : "warning"}`}
          style={{ marginBottom: 16 }}
        >
          <strong>{tenant.attention}</strong>
          <p>
            The explanation below shows what is blocked, what remains safe, and
            whether you need to act.
          </p>
        </div>
      )}
      <div className="grid two">
        <section className="card">
          <h2>Requested configuration</h2>
          {[
            ["Resource", tenant.resourceProfile, "resource"],
            ["Network", tenant.networkProfile, "network"],
            ["Access", tenant.accessProfile, "access"],
          ].map(([label, value, kind]) => (
            <div className="definition" key={label}>
              <span>{label}</span>
              <div>
                <strong>{value}</strong>
                <div className="muted small">
                  {profileDefinition(kind as "resource", value)?.summary}
                </div>
              </div>
            </div>
          ))}
          <div className="definition">
            <span>Deletion</span>
            <div>
              <strong>{tenant.deletionPolicy}</strong>
              <div className="muted small">
                {tenant.deletionPolicy === "retain"
                  ? "Infrastructure remains if the Tenant is removed."
                  : "Owned resources require exact-instance approval before cleanup."}
              </div>
            </div>
          </div>
        </section>
        <section className="card">
          <h2>Platform-managed environment</h2>
          <p className="muted">
            These capabilities are managed from your intent.
          </p>
          <ul>
            {tenant.managedCapabilities.map((item) => (
              <li key={item}>{item}</li>
            ))}
          </ul>
          <p>You do not need to configure the underlying Kubernetes objects.</p>
        </section>
      </div>
      <section className="card" style={{ marginTop: 16 }}>
        <h2>Capability readiness</h2>
        {tenant.capabilities.map((capability) => (
          <div className="capability" key={capability.type}>
            <strong>{capabilityName[capability.type]}</strong>
            <Status value={capability.state} />
            <div>
              <strong>{capability.reason}</strong>
              <div className="muted">{capability.explanation}</div>
            </div>
            <time
              className="muted small"
              dateTime={capability.lastTransitionAt}
            >
              {new Date(capability.lastTransitionAt).toLocaleString("en", {
                dateStyle: "medium",
                timeStyle: "short",
              })}
            </time>
          </div>
        ))}
      </section>
      <div className="grid two" style={{ marginTop: 16 }}>
        <section className="card">
          <h2>Recent activity</h2>
          {activity.items.length ? (
            <ActivityList items={activity.items} />
          ) : (
            <p className="muted">No recent activity for this Tenant.</p>
          )}
        </section>
        {viewer.canViewAdvanced && (
          <section className="card">
            <details>
              <summary>Advanced platform details</summary>
              <div className="definition">
                <span>Kubernetes namespace</span>
                <code>{tenant.namespaceName ?? "Not ready"}</code>
              </div>
              <div className="definition">
                <span>Generation</span>
                <code>{tenant.generation}</code>
              </div>
              <div className="definition">
                <span>Observed generation</span>
                <code>{tenant.observedGeneration}</code>
              </div>
              <div className="definition">
                <span>Placement</span>
                <span className="muted">
                  Not exposed in the current Tenant contract
                </span>
              </div>
            </details>
          </section>
        )}
      </div>
    </>
  );
}
