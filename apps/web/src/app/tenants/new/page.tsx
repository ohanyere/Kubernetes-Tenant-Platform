import { CreateTenantForm } from "@/components/create-tenant-form";
export default function CreateTenantPage() {
  return (
    <>
      <div className="page-head">
        <div>
          <h1>Create Tenant</h1>
          <p className="muted">
            Describe the environment your team needs. The platform translates
            intent into managed capabilities.
          </p>
        </div>
      </div>
      <CreateTenantForm />
    </>
  );
}
