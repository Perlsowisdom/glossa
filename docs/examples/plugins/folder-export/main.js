// SPDX-License-Identifier: Apache-2.0
// A sync in one direction, with conflicts: each note becomes <id>.md in the chosen folder. A file the person
// changed is never written over without asking.

const fileFor = (id) => id + ".md";
const textOf = (note) => "# " + (note.title || "Untitled") + "\n\n" + note.body + "\n";

// The link keeps two fingerprints: of the note as it was (fingerprint) and of the file Glossa last wrote (extra.file).
async function write(note, text) {
  await glossa.folder.write(fileFor(note.id), text);
  await remember(note.id, text, glossa.sync.hash(text));
}

async function remember(noteId, text, fileMark) {
  await glossa.links.set("note", noteId, { outsideId: fileFor(noteId), fingerprint: glossa.sync.hash(text), extra: { file: fileMark } });
}

glossa.register({
  async ready() {
    const folder = await glossa.folder.info();
    return folder.chosen && !folder.problem;
  },

  async status() {
    const folder = await glossa.folder.info();
    if (!folder.chosen) return [{ text: "Choose a folder for the copies.", tone: "warn" }];
    if (folder.problem) return [{ text: folder.problem, tone: "problem" }];
    return [{ text: "Copies go to " + folder.name, tone: "ok" }];
  },

  async sync() {
    const files = new Set((await glossa.folder.list("")).filter((e) => !e.dir).map((e) => e.name));
    const result = { checked: 0, updatedThere: 0, updatedHere: 0, conflicts: [] };
    for (let offset = 0; ; offset += 500) {
      const page = await glossa.items.list("note", { limit: 500, offset });
      for (const note of page) {
        result.checked++;
        const mine = textOf(note);
        if (!files.has(fileFor(note.id))) {
          await write(note, mine);
          result.updatedThere++;
          continue;
        }
        const theirs = await glossa.folder.read(fileFor(note.id));
        const link = await glossa.links.get("note", note.id);
        const action = glossa.sync.decide(
          glossa.sync.hash(mine), link ? link.fingerprint : "",
          glossa.sync.hash(theirs), link ? link.extra.file : "",
          mine === theirs,
        );
        if (mine === theirs) {
          await remember(note.id, mine, glossa.sync.hash(theirs));
        } else if (action === "keepOwn") {
          await write(note, mine); // only the note changed
          result.updatedThere++;
        } else if (action === "ask") {
          const cut = glossa.sync.excerpt(mine, theirs);
          result.conflicts.push({
            kind: "note", itemId: note.id, title: note.title || "Untitled", glossaExcerpt: cut.glossa, theirsExcerpt: cut.theirs,
            choices: { glossa: { label: "Replace the file" }, theirs: { label: "Leave the file" }, both: { label: "Keep both files" } },
          });
        }
        // "keepOther": only the file changed. The person edited it, and it is left alone.
      }
      if (page.length < 500) return result;
    }
  },

  async resolve({ itemId, choice }) {
    const note = await glossa.items.get("note", itemId);
    const text = textOf(note);
    if (choice === "both") {
      await glossa.folder.write(note.id + " (your changes).md", await glossa.folder.read(fileFor(itemId)));
      await write(note, text);
    } else if (choice === "glossa") {
      await write(note, text);
    } else {
      // Leave the file. The note counts as seen, the file as still changed, so Glossa asks again only if the note changes.
      const link = await glossa.links.get("note", itemId);
      await remember(itemId, text, link ? link.extra.file : "");
    }
  },
});
