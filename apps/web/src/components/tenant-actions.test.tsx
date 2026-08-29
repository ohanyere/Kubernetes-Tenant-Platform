import { render, screen } from "@testing-library/react";
import userEvent from "@testing-library/user-event";
import { describe, expect, it } from "vitest";
import { mockTenants } from "@/platform/mock-data";
import { TenantActions } from "./tenant-actions";
describe("Tenant actions", () => {
  it("honors capability permissions", () => {
    render(
      <TenantActions
        tenant={mockTenants[0]}
        canEdit={false}
        canDelete={false}
      />,
    );
    expect(screen.queryByRole("button")).not.toBeInTheDocument();
  });
  it("explains reduced permissions during profile editing", async () => {
    const user = userEvent.setup();
    render(<TenantActions tenant={mockTenants[0]} canEdit canDelete />);
    await user.click(screen.getByRole("button", { name: "Change profiles" }));
    await user.selectOptions(
      screen.getByLabelText("Access profile"),
      "read-only",
    );
    expect(
      screen.getByText(
        /may reduce capacity, connectivity, or team permissions/,
      ),
    ).toBeVisible();
  });
  it("requires deliberate exact-instance deletion approval", async () => {
    const user = userEvent.setup();
    render(<TenantActions tenant={mockTenants[0]} canEdit canDelete />);
    await user.click(screen.getByRole("button", { name: "Retire Tenant" }));
    await user.click(screen.getByText("Clean up infrastructure"));
    const approve = screen.getByRole("button", {
      name: "Approve destructive cleanup",
    });
    expect(approve).toBeDisabled();
    await user.click(screen.getByRole("checkbox"));
    await user.type(
      screen.getByLabelText(/Type checkout-development/),
      "checkout-development",
    );
    expect(approve).toBeEnabled();
  });
});
