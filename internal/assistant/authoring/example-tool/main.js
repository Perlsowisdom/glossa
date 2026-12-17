// SPDX-License-Identifier: Apache-2.0
// A small tool: one menu entry that reads the open note or sermon and says how many words it has.
glossa.register({
  async menu(call) {
    if (!call.itemId) throw new Error("Write something first");
    const item = await glossa.items.get(call.where, call.itemId);
    const words = (item.body || "").split(/\s+/).filter(Boolean).length;
    glossa.ui.notice((item.title || "This item") + " has " + words + " words");
  },
});
