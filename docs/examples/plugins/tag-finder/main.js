// SPDX-License-Identifier: Apache-2.0
// The plugin built step by step in docs/plugin-tutorial.md: one menu entry and one command, both read-only.

async function notesTagged(tags) {
  // list gives at most 500 at a time, newest first, so read page by page.
  const found = [];
  for (let offset = 0; ; offset += 500) {
    const page = await glossa.items.list("note", { limit: 500, offset });
    found.push(...page.filter((n) => (n.tags || []).some((t) => tags.includes(t))));
    if (page.length < 500) return found;
  }
}

glossa.register({
  async menu(call) {
    const note = await glossa.items.get("note", call.itemId);
    const tags = note.tags || [];
    if (!tags.length) {
      glossa.ui.notice("This note has no tags yet");
      return;
    }
    const others = (await notesTagged(tags)).filter((n) => n.id !== note.id);
    glossa.ui.notice("Other notes with the same tags: " + others.length);
  },

  async command(id, args) {
    if (id !== "find_by_tag") return;
    const titles = (await notesTagged([args.tag])).map((n) => n.title || "(untitled)");
    return { text: titles.join("\n") || "No notes have that tag.", data: { titles } };
  },
});
