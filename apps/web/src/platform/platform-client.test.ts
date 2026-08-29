import { describe, expect, it, vi } from "vitest";
import type { PlatformClient } from "./client";
import { selectPlatformClient } from "./platform-client";

const client = (name: string) => ({ name }) as unknown as PlatformClient;

describe("platform client selection", () => {
  it("defaults explicitly to HTTP and selects demo only for mock mode", () => {
    const http = client("http");
    const demo = client("demo");
    expect(selectPlatformClient(undefined, http, demo)).toBe(http);
    expect(selectPlatformClient("http", http, demo)).toBe(http);
    expect(selectPlatformClient("mock", http, demo)).toBe(demo);
  });

  it("fails closed for an unknown mode instead of falling back to demo", () => {
    expect(() => selectPlatformClient("automatic", client("http"), client("demo"))).toThrow(
      "PLATFORM_CLIENT_MODE must be http or mock",
    );
  });

  it("does not invoke either client while selecting", () => {
    const getPlatformHealth = vi.fn();
    selectPlatformClient("mock", { getPlatformHealth } as unknown as PlatformClient, client("demo"));
    expect(getPlatformHealth).not.toHaveBeenCalled();
  });
});
