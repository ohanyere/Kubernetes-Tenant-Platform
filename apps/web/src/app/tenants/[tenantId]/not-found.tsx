import Link from "next/link";
export default function TenantNotFound() {
  return (
    <div className="card">
      <h1>Tenant not found</h1>
      <p className="muted">
        It may have been retired or is outside your scope.
      </p>
      <Link className="button" href="/tenants">
        Return to Tenants
      </Link>
    </div>
  );
}
