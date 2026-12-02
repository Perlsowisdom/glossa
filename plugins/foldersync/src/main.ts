// Folder sync as a Glossa plugin: Glossa's encrypted sync files live in "Glossa Sync" inside a folder the person chose, and the
// person's own sync service (OneDrive, Dropbox, Google Drive, iCloud, Syncthing) copies that folder between their devices. This plugin
// only moves encrypted files by name. Glossa holds their contents and does all the encrypting, merging and checking. See ../README.md.

// The sync root: the folder Glossa makes inside the one the person chose. Names from Glossa are below it.
const ROOT = "Glossa Sync";

const under = (name: string) => (name === "" ? ROOT : `${ROOT}/${name}`);

async function status(): Promise<StatusLine[]> {
  const info = await glossa.syncFolder.info();
  if (!info.chosen) return [{ text: "Choose the folder your sync service copies between your devices.", tone: "warn" }];
  if (info.problem) return [{ text: info.problem, tone: "problem" }];
  return [{ text: `Glossa keeps its encrypted files in the “${ROOT}” folder inside this folder.`, tone: "ok" }];
}

glossa.register({
  status,
  // The six places Glossa keeps its sync files (see PluginHandlers in glossa.d.ts). Every call goes straight to the host, which
  // checks that the path stays inside the chosen folder, never follows a link, writes through a temporary file and says
  // "not_exist", "exists", "folder_missing" or "disk_full" in the error's code; nothing here needs to look at the bytes.
  list: ({ dir }) => glossa.syncFolder.list(under(dir)),
  read: ({ name }) => glossa.syncFolder.read(under(name)),
  create: ({ name, data }) => glossa.syncFolder.create(under(name), data),
  replace: ({ from, to }) => glossa.syncFolder.replace(under(from), under(to)),
  remove: ({ name }) => glossa.syncFolder.remove(under(name)),
  removeAll: ({ dir }) => glossa.syncFolder.removeAll(under(dir)),
});
