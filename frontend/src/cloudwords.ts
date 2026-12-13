// The words for a folder inside Google Drive, iCloud Drive, OneDrive or Dropbox (cloud.check). Kept apart from the pages
// so they can be tested.

export interface CloudCheck {
  cloud: boolean; service?: string; name?: string; tip?: string; online_only: number; message?: string;
}

const ONLY_IN_CLOUD = "This file is only in the cloud. Choose 'Always keep on this device' for the folder in your cloud app.";

// cloudLine is the line to show under a folder the person chose: the one-line tip for its cloud service, and a warning
// when some of its files are only in the cloud. It is "" for an ordinary folder.
export function cloudLine(c: CloudCheck | null | undefined): string {
  if (!c) return "";
  const parts: string[] = [];
  if (c.cloud && c.tip) parts.push(c.tip);
  if (c.online_only > 0) {
    parts.push(c.online_only === 1 ? ONLY_IN_CLOUD : `${c.online_only} files here are only in the cloud. Choose 'Always keep on this device' for the folder in your cloud app.`);
  }
  return parts.join(" ");
}

// cloudLines gives one line for several folders: the same advice is said once.
export function cloudLines(checks: (CloudCheck | null | undefined)[]): string {
  return [...new Set(checks.map(cloudLine).filter(Boolean))].join(" ");
}

// CLOUD_GUIDE is the short guide shown with the sync folder: how to use each cloud service's folder. Glossa signs in to none
// of them; each one's own app copies the folder.
export const CLOUD_GUIDE: { name: string; steps: string }[] = [
  { name: "Google Drive", steps: "Install Google Drive for desktop and make a folder inside My Drive. In the app's settings, keep My Drive on this computer (\"Mirror files\") rather than streaming it, so the files are really here." },
  { name: "iCloud Drive", steps: "On Windows, install iCloud for Windows, make a folder in iCloud Drive, right-click it and choose \"Always keep on this device\". On a Mac, use a folder in iCloud Drive; if a file shows a cloud icon, choose Download Now. Linux has no iCloud app." },
  { name: "OneDrive", steps: "Make a folder in OneDrive, right-click it and choose \"Always keep on this device\"." },
  { name: "Dropbox", steps: "Make a folder in Dropbox. If you use online-only files, right-click it and choose \"Make available offline\"." },
];

export const CLOUD_GUIDE_NOTE = "Glossa never signs in to these services. Your sync password still encrypts everything in the folder, so the service only sees scrambled files.";
