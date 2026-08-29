import Link from "next/link";
import { TenantTable } from "@/components/tenant-table";
import { platformClient } from "@/platform/platform-client";
import { listRequestFromParams } from "@/platform/queries";
export default async function TenantsPage({
  searchParams,
}: {
  searchParams: Promise<Record<string, string | string[] | undefined>>;
}) {
  const params = await searchParams;
  const request = listRequestFromParams(params);
  const response = await platformClient.listTenants(request);
  const pageHref = (cursor?: string) => {
    const query = new URLSearchParams();
    for (const [key, value] of Object.entries(params))
      if (typeof value === "string" && key !== "cursor") query.set(key, value);
    if (cursor) query.set("cursor", cursor);
    return `/tenants?${query}`;
  };
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Tenants</h1>
          <p className="muted">
            Search and operate platform-managed engineering environments.
          </p>
        </div>
        <Link className="button primary" href="/tenants/new">
          Create Tenant
        </Link>
      </div>
      <section className="card flush">
        <form className="toolbar" action="/tenants">
          <label>
            <span className="small">Search</span>
            <input
              name="q"
              defaultValue={request.search}
              placeholder="Tenant, team, or environment"
            />
          </label>
          <label>
            <span className="small">Team</span>
            <select name="team" defaultValue={request.team ?? ""}>
              <option value="">All teams</option>
              {response.facets.teams.map((team) => (
                <option key={team}>{team}</option>
              ))}
            </select>
          </label>
          <label>
            <span className="small">Environment</span>
            <select name="environment" defaultValue={request.environment ?? ""}>
              <option value="">All environments</option>
              {response.facets.environments.map((environment) => (
                <option key={environment}>{environment}</option>
              ))}
            </select>
          </label>
          <label>
            <span className="small">Status</span>
            <select name="phase" defaultValue={request.phases?.[0] ?? ""}>
              <option value="">All statuses</option>
              {[
                "Pending",
                "Provisioning",
                "Ready",
                "Degraded",
                "Terminating",
              ].map((phase) => (
                <option key={phase}>{phase}</option>
              ))}
            </select>
          </label>
          <input type="hidden" name="sort" value={request.sort.field} />
          <button className="button" type="submit">
            Apply
          </button>
          <Link className="button" href="/tenants">
            Clear
          </Link>
        </form>
        <TenantTable tenants={response.items} />
        <div className="pagination">
          <span className="muted small">
            Showing {response.items.length} of {response.page.total}; results
            are paged by the platform
          </span>
          <div>
            {response.page.previousCursor && (
              <Link
                className="button"
                href={pageHref(response.page.previousCursor)}
              >
                Previous
              </Link>
            )}{" "}
            {response.page.nextCursor && (
              <Link
                className="button"
                href={pageHref(response.page.nextCursor)}
              >
                Next
              </Link>
            )}
          </div>
        </div>
      </section>
    </>
  );
}
