import { describe, expect, it } from "vitest";
import { indicator } from "./syncwords";
import type { SyncStatus } from "./syncwords";

const status = (o: Partial<SyncStatus> = {}): SyncStatus => ({
  configured: true, device_id: "d", device_name: "Desk", unlocked: true, password_saved: false, last_sync: Date.parse("2026-11-12T11:55:00Z"),
  pending_changes: 0, conflicts: 0, automatic: true, syncing: false, ...o,
});

describe("indicator", () => {
  const now = new Date("2026-11-12T12:00:00Z");
  it("covers each state", () => {
    expect(indicator(status({ last_sync: undefined }), now)?.state).toBe("pending");
    expect(indicator(status({ unlocked: false }), now)?.state).toBe("locked");
    expect(indicator(status({ syncing: true }), now)?.state).toBe("syncing");
    expect(indicator(status({ last_error: "the disk is full" }), now)?.state).toBe("problem");
    expect(indicator(status({ automatic: false }), now)?.state).toBe("off");
    expect(indicator(status(), now)).toEqual({ state: "ok", short: "Synced", label: "Synced: 5 minutes ago" });
  });
});

