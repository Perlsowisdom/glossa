// docs/editor-behaviour.md, "Markdown as you type": each row typed into a note in the real app.

const fresh = async (t) => {
  await t.openNote("");
  await t.focusEnd();
};

export default [
  {
    row: "Type `**word**`: bold, and the stars disappear",
    shot: "md-04-bold.png",
    async run(t) {
      await fresh(t);
      await t.type("Grace is **free** today");
      t.assert.equal(await t.editor().locator("strong").first().textContent(), "free");
      t.assert.equal((await t.blocks())[0].text, "Grace is free today");
      t.assert.equal(await t.saved(), "Grace is **free** today");
    },
  },
];
