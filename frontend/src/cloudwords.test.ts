import { describe, expect, it } from "vitest";
import { CLOUD_GUIDE, cloudLine, cloudLines } from "./cloudwords";

describe("cloudLine", () => {
  it("is empty for an ordinary folder and for nothing", () => {
    expect(cloudLine({ cloud: false, online_only: 0 })).toBe("");
    expect(cloudLine(null)).toBe("");
  });
  it("gives the tip for a cloud folder", () => {
    expect(cloudLine({ cloud: true, service: "onedrive", name: "OneDrive", tip: "This folder is in OneDrive.", online_only: 0 })).toBe("This folder is in OneDrive.");
  });
  it("warns in plain words about files only in the cloud", () => {
    expect(cloudLine({ cloud: false, online_only: 1 })).toBe("This file is only in the cloud. Choose 'Always keep on this device' for the folder in your cloud app.");
    expect(cloudLine({ cloud: true, tip: "Tip.", online_only: 3 })).toBe("Tip. 3 files here are only in the cloud. Choose 'Always keep on this device' for the folder in your cloud app.");
  });
  it("says the same advice once for several folders", () => {
    const c = { cloud: true, tip: "Tip.", online_only: 0 };
    expect(cloudLines([c, c, null])).toBe("Tip.");
  });
});

describe("CLOUD_GUIDE", () => {
  it("covers the four services with a step each", () => {
    expect(CLOUD_GUIDE.map((g) => g.name)).toEqual(["Google Drive", "iCloud Drive", "OneDrive", "Dropbox"]);
    expect(CLOUD_GUIDE.every((g) => g.steps.length > 20)).toBe(true);
    expect(CLOUD_GUIDE.find((g) => g.name === "iCloud Drive")?.steps).toContain("Always keep on this device");
  });
});
