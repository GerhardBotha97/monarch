import { describe, expect, it } from "vitest";
import { formatUTC, humanizeAction, formatUptime } from "./format";

describe("format helpers", () => {
  it("renders timestamps in UTC", () => {
    expect(formatUTC("2026-12-12T06:00:00Z")).toContain("12 Dec 2026");
    expect(formatUTC(null)).toBe("—");
  });

  it("humanizes known audit actions and preserves unknown ones", () => {
    expect(humanizeAction("report.imported")).toBe("Report imported");
    expect(humanizeAction("custom.event")).toBe("custom.event");
  });

  it("formats uptime", () => {
    expect(formatUptime(10)).toBe("10s");
    expect(formatUptime(90)).toBe("1m");
    expect(formatUptime(3700)).toBe("1h 1m");
  });
});
