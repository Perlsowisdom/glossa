# 0032: Seeing where books are kept, and freeing space

Status: Proposed (the user approved the first step on 25 December 2026). Builds on ADR 0013 (folder sync).

## Decision

- **Each device says what it holds.** After downloading, a sync writes the setting `storage.holds.<device-id>`: the device's
  name, the `shared_files` ids on it and when that last changed. Only that device writes it, so it never conflicts, and it is
  written only when the list changes. A setting, not a new table, so a device with an older Glossa can still read the folder.
  Forgetting a device removes its list.
- **A list from another device is information, not proof.** It is as old as that device's last sync.
- **`storage.overview`** lists the places (library folders, this device's Bibles, the synced copy, other devices) and which
  books and Bibles each has.
- **`storage.free`** removes only a book file that sync downloaded, never one the person added. First it reads the whole synced
  copy back and checks it, and it refuses if the local file has changed since it was downloaded. The book is remembered as
  freed (local sync state), so a sync does not fetch it straight back; `sync.fetch` or opening it does.
- Bibles cannot be freed: removing a module on one device removes it on all (ADR 0013).

## Limits

With a cloud folder, "the synced copy is whole" means whole in the folder on this computer. Glossa cannot tell whether the
cloud app has uploaded it. The screen says so.
