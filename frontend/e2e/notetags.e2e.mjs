// Bug list 7 and 8: a note's verses and tags come off with a small ×, with Undo; tags are suggested; several notes are tagged at once.

const tagsOf = async (t, id) => (await t.app.run("note.get", { id })).tags;
const until = async (t, fn, want, what) => {
  let got;
  for (let i = 0; i < 40; i++) {
    got = JSON.stringify(await fn());
    if (got === JSON.stringify(want)) return;
    await t.page.waitForTimeout(150);
  }
  t.assert.equal(got, JSON.stringify(want), what);
};

export default [
  {
    row: "Notes: × takes a note off its verses and Undo puts it back; a suggested tag is added; several notes are tagged and untagged at once, with Undo",
    shot: "note-tags.png",
    async run(t) {
      const { page, app } = t;
      const a = await app.run("note.create", { title: "Tag one", body: "x", ref: "John 3:16", tags: ["zeal"] });
      const b = await app.run("note.create", { title: "Tag two", body: "x", tags: ["grace"] });
      await t.settled();
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, a.id);
      await t.current(".note-page");
      const chips = page.locator(`${t.root} .page-chips`);

      // The × is hidden until the chip is pointed at or has the keyboard.
      const x = chips.getByRole("button", { name: "Remove John 3:16" });
      const seen = () => x.evaluate((e) => getComputedStyle(e).opacity);
      await page.mouse.move(0, 0);
      t.assert.equal(await seen(), "0");
      await chips.locator(".chip-verse").first().hover();
      t.assert.equal(await seen(), "1", "shown on hover");
      await page.mouse.move(0, 0);
      await chips.locator("button.chip-verse").focus();
      await page.keyboard.press("Tab");
      t.assert.ok(await x.evaluate((e) => e === document.activeElement), "Tab goes to the ×");
      t.assert.equal(await seen(), "1", "shown with the keyboard");
      await t.shot("note-tags-verse-x.png");
      await page.keyboard.press("Enter");
      await chips.getByRole("button", { name: "+ verses" }).waitFor();
      t.assert.ok(!(await app.run("note.get", { id: a.id })).ref, "off its verses");
      await page.locator(`${t.root} .msg`).getByRole("button", { name: "Undo" }).click();
      await x.waitFor({ state: "attached" });
      t.assert.equal((await app.run("note.get", { id: a.id })).ref.display, "John 3:16");

      // Typing part of a tag in use suggests it; the arrow and Enter add it.
      await chips.getByRole("button", { name: "+ tag" }).click();
      await page.keyboard.type("gra", { delay: 30 });
      await chips.locator(".tag-opt", { hasText: "grace" }).waitFor();
      await t.shot("note-tags-suggest.png");
      await page.keyboard.press("ArrowDown");
      await page.keyboard.press("Enter");
      await until(t, () => tagsOf(t, a.id), ["grace", "zeal"], "the suggested tag is saved");

      // Two notes at once, from the list.
      await page.keyboard.press("Escape");
      await page.locator(`${t.root} .crumb-back`).click();
      const card = (name) => page.locator(".work-card:visible", { hasText: name });
      await card("Tag one").hover();
      await card("Tag one").getByRole("checkbox").click();
      await card("Tag two").click({ modifiers: ["Control"] });
      const bar = page.locator(".pick-bar");
      await bar.getByText("2 selected").waitFor();
      await bar.getByRole("button", { name: "+ tag" }).click();
      await page.keyboard.type("lent", { delay: 30 });
      await page.keyboard.press("Enter");
      await until(t, () => tagsOf(t, a.id), ["grace", "lent", "zeal"], "added to the first");
      await until(t, () => tagsOf(t, b.id), ["grace", "lent"], "and the second");
      await bar.getByRole("button", { name: "Remove tag lent from the selected notes" }).waitFor({ state: "attached" });
      await t.shot();
      // zeal is on one of them; taking it off and Undo give it back to that one only.
      await bar.locator(".doc-chip-wrap", { hasText: "zeal" }).hover();
      await bar.getByRole("button", { name: "Remove tag zeal from the selected notes" }).click();
      await until(t, () => tagsOf(t, a.id), ["grace", "lent"], "zeal is off");
      await page.locator(".work-view .msg:visible").getByRole("button", { name: "Undo" }).click();
      await until(t, () => tagsOf(t, a.id), ["grace", "lent", "zeal"], "zeal is back");
      t.assert.deepEqual(await tagsOf(t, b.id), ["grace", "lent"]);
      for (const n of [a, b]) await app.run("note.delete", { id: n.id });
    },
  },
];
