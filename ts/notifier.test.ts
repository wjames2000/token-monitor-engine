import { describe, it, expect, vi, beforeEach } from "vitest";
import { Notifier, formatNumber } from "./notifier";
import { DEFAULT_CONFIG } from "./config";

describe("Notifier", () => {
  beforeEach(() => {
    vi.restoreAllMocks();
  });

  it("outputs info when enabled and level is info", () => {
    const config = { ...DEFAULT_CONFIG, notifications: { enabled: true, desktop: false, level: "info" as const } };
    const notifier = new Notifier(config);
    const spy = vi.spyOn(console, "log").mockImplementation(() => {});

    notifier.info("gpt-4o", 1200, 800, 200, 0.0165);

    expect(spy).toHaveBeenCalledTimes(1);
    const msg = spy.mock.calls[0][0] as string;
    expect(msg).toContain("gpt-4o");
    expect(msg).toContain("1,200");
    expect(msg).toContain("800");
    expect(msg).toContain("200");
    expect(msg).toContain("cached");
    expect(msg).toContain("0.016500");
  });

  it("suppresses info when level is warning", () => {
    const config = { ...DEFAULT_CONFIG, notifications: { enabled: true, desktop: false, level: "warning" as const } };
    const notifier = new Notifier(config);
    const spy = vi.spyOn(console, "log").mockImplementation(() => {});

    notifier.info("gpt-4o", 100, 50, 0, 0.001);
    expect(spy).not.toHaveBeenCalled();
  });

  it("outputs warning when budget is near limit", () => {
    const config = { ...DEFAULT_CONFIG, notifications: { enabled: true, desktop: false, level: "info" as const } };
    const notifier = new Notifier(config);
    const spy = vi.spyOn(console, "log").mockImplementation(() => {});

    notifier.warning({
      daily_cost: 0.85, daily_limit: 1.0, daily_warning: true, daily_exceeded: false,
      monthly_cost: 5.0, monthly_limit: 20.0, monthly_warning: false, monthly_exceeded: false,
    });

    expect(spy).toHaveBeenCalledTimes(1);
    expect(spy.mock.calls[0][0]).toContain("85%");
  });

  it("outputs exceeded when over limit", () => {
    const config = { ...DEFAULT_CONFIG, notifications: { enabled: true, desktop: false, level: "info" as const } };
    const notifier = new Notifier(config);
    const spy = vi.spyOn(console, "log").mockImplementation(() => {});

    notifier.exceeded({
      daily_cost: 1.20, daily_limit: 1.0, daily_warning: false, daily_exceeded: true,
      monthly_cost: 5.0, monthly_limit: 20.0, monthly_warning: false, monthly_exceeded: false,
    });

    expect(spy).toHaveBeenCalledTimes(1);
    expect(spy.mock.calls[0][0]).toContain("exceeded");
  });

  it("outputs error to stderr", () => {
    const config = { ...DEFAULT_CONFIG, notifications: { enabled: true, desktop: false, level: "info" as const } };
    const notifier = new Notifier(config);
    const spy = vi.spyOn(console, "error").mockImplementation(() => {});

    notifier.error("test error");
    expect(spy).toHaveBeenCalledWith("[TokenMonitor] test error");
  });

  it("suppresses all output when disabled", () => {
    const config = { ...DEFAULT_CONFIG, notifications: { enabled: false, desktop: false, level: "info" as const } };
    const notifier = new Notifier(config);
    const logSpy = vi.spyOn(console, "log").mockImplementation(() => {});
    const errSpy = vi.spyOn(console, "error").mockImplementation(() => {});

    notifier.info("test", 1, 1, 0, 0.01);
    notifier.warning({
      daily_cost: 0.9, daily_limit: 1.0, daily_warning: true, daily_exceeded: false,
      monthly_cost: 0, monthly_limit: 20.0, monthly_warning: false, monthly_exceeded: false,
    });
    notifier.error("test error");

    expect(logSpy).not.toHaveBeenCalled();
    expect(errSpy).not.toHaveBeenCalled();
  });
});

describe("formatNumber", () => {
  it("formats with thousand separators", () => {
    expect(formatNumber(1234)).toBe("1,234");
    expect(formatNumber(0)).toBe("0");
    expect(formatNumber(1000000)).toBe("1,000,000");
  });
});
