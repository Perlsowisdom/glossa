// A fixture plugin for the tests (T102): the button asks Glossa for the file of the book named in its settings and
// records what came back, as the status line, numbered so a test can tell one answer from the one before.
// It never sends the file anywhere.
glossa.register({
  async button(call) {
    const id = await glossa.settings.get("bookId");
    const n = (Number(await glossa.settings.get("count")) || 0) + 1;
    let last;
    try {
      const f = await glossa.books.file(id);
      last = "#" + n + " got " + f.name + " (" + f.format + ")";
    } catch (e) {
      last = "#" + n + " no file: " + (e.code || "error");
    }
    await glossa.settings.set("count", String(n));
    await glossa.settings.set("last", last);
    glossa.ui.notice("File sender: " + last);
    return last;
  },
  async status() {
    const last = await glossa.settings.get("last");
    return [{ text: last ? "Last answer: " + last : "Nothing asked yet.", tone: "ok" }];
  },
});
