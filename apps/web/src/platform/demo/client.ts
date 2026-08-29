import { MockPlatformClient } from "../mock-client";
import { demoHealth, type DemoScenario } from "./scenarios";

export class DemoPlatformClient extends MockPlatformClient {
  constructor(private readonly scenario: DemoScenario = "mixed") { super(); }
  override async getPlatformHealth() { return demoHealth(this.scenario); }
}
