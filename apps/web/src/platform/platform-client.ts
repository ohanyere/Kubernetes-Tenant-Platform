import type { PlatformClient } from "./client";
import { DemoPlatformClient } from "./demo/client";
import { parseDemoScenario } from "./demo/scenarios";
import { httpPlatformClient } from "./http-client";

export type PlatformClientMode = "http" | "mock";
export function selectPlatformClient(mode: string | undefined, http: PlatformClient, demo: PlatformClient): PlatformClient {
  if (mode === undefined || mode === "" || mode === "http") return http;
  if (mode === "mock") return demo;
  throw new Error("PLATFORM_CLIENT_MODE must be http or mock");
}

const configuredMode = process.env.NEXT_PUBLIC_PLATFORM_CLIENT_MODE ?? process.env.PLATFORM_CLIENT_MODE;
export const isDemoMode = configuredMode === "mock";
const demoClient = new DemoPlatformClient(parseDemoScenario(process.env.DEMO_SCENARIO));
export const platformClient = selectPlatformClient(configuredMode, httpPlatformClient, demoClient);
