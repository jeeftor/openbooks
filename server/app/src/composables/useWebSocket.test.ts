import { describe, expect, it } from "vitest";
import { getWsUrl } from "./useWebSocket";

describe("getWsUrl", () => {
  it("includes a stable per-tab identity for reconnects", () => {
    const first = getWsUrl();
    const second = getWsUrl();

    expect(first).toBe(second);
    const url = new URL(first);
    expect(url.protocol).toBe("ws:");
    expect(url.searchParams.get("tab")).toBeTruthy();
  });
});
