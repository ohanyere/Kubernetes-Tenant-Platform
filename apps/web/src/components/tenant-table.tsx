import Link from "next/link";
import type { TenantSummary } from "@/domain/platform";
import { Status } from "./status";
export function TenantTable({ tenants }: { tenants: TenantSummary[] }) {
  return (
    <div className="table-scroll">
      <table>
        <thead>
          <tr>
            <th>Tenant</th>
            <th>Team / environment</th>
            <th>Status</th>
            <th>Resource</th>
            <th>Network</th>
            <th>Access</th>
            <th>Updated</th>
          </tr>
        </thead>
        <tbody>
          {tenants.map((tenant) => (
            <tr key={tenant.id}>
              <td>
                <Link className="table-link" href={`/tenants/${tenant.id}`}>
                  {tenant.name}
                </Link>
                {tenant.attention && (
                  <div className="small muted">{tenant.attention}</div>
                )}
              </td>
              <td>
                {tenant.team}
                <div className="small muted">{tenant.environment}</div>
              </td>
              <td>
                <Status value={tenant.phase} />
              </td>
              <td>{tenant.resourceProfile}</td>
              <td>{tenant.networkProfile}</td>
              <td>{tenant.accessProfile}</td>
              <td>
                <time dateTime={tenant.updatedAt}>
                  {new Date(tenant.updatedAt).toLocaleDateString("en", {
                    month: "short",
                    day: "numeric",
                  })}
                </time>
              </td>
            </tr>
          ))}
        </tbody>
      </table>
      {!tenants.length && (
        <div className="card">
          <strong>No Tenants match these filters.</strong>
          <p className="muted">Adjust the search or remove a filter.</p>
        </div>
      )}
    </div>
  );
}
