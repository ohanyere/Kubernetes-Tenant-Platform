import { render, screen } from "@testing-library/react";
import { describe, expect, it } from "vitest";
import { Status } from "./status";
describe("readiness status", () => {
  it("uses explicit text independent of color", () => {
    render(<Status value="False" />);
    expect(screen.getByText("Not ready")).toBeVisible();
  });
  it("shows phase text", () => {
    render(<Status value="Degraded" />);
    expect(screen.getByText("Degraded")).toBeVisible();
  });
});
