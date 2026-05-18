import { describe, it, expect } from "vitest";
import { initConfig, DEFAULT_CONFIG } from "./config";

describe("initConfig", () => {
  it("returns default config when no user config provided", () => {
    const input = { opencodeConfig: {} };
    const config = initConfig(input);
    expect(config.notifications.enabled).toBe(true);
    expect(config.budget.daily_limit).toBe(1.0);
    expect(config.budget.monthly_limit).toBe(20.0);
    expect(config.data.prune_days).toBe(90);
  });

  it("merges user config over defaults", () => {
    const input = {
      opencodeConfig: {
        pluginsConfig: {
          tokenMonitor: {
            budget: { daily_limit: 5.0, monthly_limit: 100.0 },
            notifications: { enabled: false },
          },
        },
      },
    };
    const config = initConfig(input);
    expect(config.budget.daily_limit).toBe(5.0);
    expect(config.budget.monthly_limit).toBe(100.0);
    expect(config.notifications.enabled).toBe(false);
    expect(config.data.prune_days).toBe(90); // unchanged
  });

  it("fixes invalid daily_limit to default", () => {
    const input = {
      opencodeConfig: {
        pluginsConfig: {
          tokenMonitor: {
            budget: { daily_limit: 0, monthly_limit: 0 },
          },
        },
      },
    };
    const config = initConfig(input);
    expect(config.budget.daily_limit).toBe(1.0);
    expect(config.budget.monthly_limit).toBe(20.0);
  });

  it("preserves pricing overrides", () => {
    const input = {
      opencodeConfig: {
        pluginsConfig: {
          tokenMonitor: {
            pricing: {
              "gpt-4o": { input: 1.0, output: 2.0, output_cached: 1.0 },
            },
          },
        },
      },
    };
    const config = initConfig(input);
    expect(config.pricing["gpt-4o"]).toEqual({
      input: 1.0,
      output: 2.0,
      output_cached: 1.0,
    });
  });
});
