// A fixture plugin for the tests: it keeps its state in Glossa and talks to nothing outside.
glossa.register({
  async ready() {
    return !!(await glossa.secret.get());
  },
  async menu(call) {
    if (call.id === "send") {
      if (!call.itemId) throw new Error("Write something first");
      const item = await glossa.items.get(call.where, call.itemId);
      await glossa.links.set(call.where, call.itemId, { outsideId: "out-" + call.itemId, fingerprint: glossa.sync.hash(item.title, item.body) });
      glossa.ui.notice("Sent " + (item.title || "your item") + " to Fixture");
      return { sent: true };
    }
    if (call.id === "map") {
      const answers = await glossa.ui.dialog({
        title: "Map fields",
        intro: "Choose where each Fixture field goes.",
        fields: [
          { id: "type", type: "select", label: "Kind of page", options: [{ value: "page", label: "Page" }, { value: "task", label: "Task" }] },
          { id: "withDate", type: "checkbox", label: "Include the date" },
          { id: "day", type: "date", label: "Day" },
          { id: "title", type: "text", label: "Title prefix" },
          { id: "fields", type: "mapping", label: "Fields", options: [{ value: "title", label: "Title" }, { value: "body", label: "Text" }, { value: "tags", label: "Tags" }],
            rows: [{ id: "name", label: "Name", value: "title" }, { id: "notes", label: "Notes" }] },
        ],
        ok: "Save mapping",
      });
      if (!answers) return { saved: false };
      await glossa.settings.set("lastChoice", JSON.stringify(answers.fields));
      glossa.ui.notice("Mapping saved: " + answers.fields.name + " and " + (answers.fields.notes || "nothing"));
      return { saved: true, answers };
    }
    glossa.ui.notice("Fixture tools opened");
  },
  async button(call) {
    glossa.ui.notice("Fixture checked");
    return call.id;
  },
  async status() {
    const key = await glossa.secret.get();
    return [{ text: key ? "A key is saved." : "No key yet.", tone: key ? "ok" : "warn" }];
  },
  async sync(call) {
    return {
      checked: 12, updatedThere: 3, updatedHere: 2,
      conflicts: [{ kind: "note", itemId: "note-conflict", title: "A note that changed twice", glossaExcerpt: "Glossa words", theirsExcerpt: "Their words" }],
    };
  },
  async resolve(call) {
    await glossa.settings.set("lastChoice", call.choice);
  },
});
