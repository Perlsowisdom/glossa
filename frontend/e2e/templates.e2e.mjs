// Bug list 10: a sermon or note starts from a template; one can be saved, changed, shared as a file and deleted.

import { existsSync, rmSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";

export default [
  {
    row: "Templates: a sermon is saved as one, changed, used for a new sermon, shared as a file and deleted with Undo; a note starts from one",
    shot: "templates.png",
    async run(t) {
      const { page, app } = t;
      page.setDefaultTimeout(8000);
      const root = () => page.locator(".view:visible");
      const named = async (name) => (await app.run("template.list")).find((x) => x.name === name);
      const until = async (fn, what) => {
        for (let i = 0; i < 40; i++) {
          if (await fn()) return;
          await page.waitForTimeout(150);
        }
        t.assert.fail(what);
      };
      const go = (hash) => page.evaluate((h) => { location.hash = h; }, hash);
      const bodies = async () => (await app.run("document.list", {})).map((d) => d.id);
      const made = [];

      // Save a sermon as a template.
      const src = await app.run("document.create", { title: "Easter outline", body: "# Welcome\n\n# The empty tomb\n" });
      made.push(src.id);
      await go(`#sermons/${src.id}`);
      await page.locator(".page-text [contenteditable]:visible").waitFor();
      await root().getByRole("button", { name: "Sermon actions" }).click();
      await page.locator(".popover").getByRole("menuitem", { name: "Save as a template…" }).click();
      const box = page.getByRole("textbox", { name: "Name of the template" });
      await box.waitFor();
      t.assert.equal(await box.inputValue(), "Easter outline");
      await t.shot("templates-save.png");
      await box.fill("My outline");
      await page.keyboard.press("Enter");
      await until(() => named("My outline"), "the template is saved");

      // Change it: typing in its page is saved.
      await root().getByRole("button", { name: "Show templates" }).click();
      await root().getByRole("button", { name: "Edit My outline" }).click();
      const text = page.locator(".page-text [contenteditable]:visible");
      await text.click();
      await page.keyboard.press("Control+End");
      await page.keyboard.type("Closing prayer", { delay: 15 });
      await until(async () => (await named("My outline")).body.includes("Closing prayer"), "typing changes the template");
      await t.shot("templates-edit.png");
      await root().getByRole("button", { name: "Templates", exact: true }).click();
      await root().getByRole("button", { name: "Edit My outline" }).waitFor();

      // A new sermon from it has its text; the template stays as it is.
      await go("#sermons");
      await root().getByRole("button", { name: "New", exact: true }).click();
      await page.locator(".popover").getByRole("menuitem", { name: "From a template…" }).click();
      const menu = page.locator(".template-menu");
      await menu.waitFor();
      const before = await bodies();
      await menu.getByRole("menuitem", { name: "My outline" }).click();
      await page.locator(".page-text [contenteditable]:visible h1", { hasText: "The empty tomb" }).waitFor();
      const fresh = (await bodies()).filter((id) => !before.includes(id));
      t.assert.equal(fresh.length, 1);
      made.push(fresh[0]);
      t.assert.match((await app.run("document.get", { id: fresh[0] })).body, /Closing prayer/);

      // A note from a template: not made until something is typed.
      await app.run("template.save", { kind: "note", name: "Passage notes", body: "# What it means\n" });
      const notes = async () => (await app.run("note.search", { query: "Seed grows" })).length;
      await go("#notes");
      await root().getByRole("button", { name: "New", exact: true }).click();
      await page.locator(".popover").getByRole("menuitem", { name: "From a template…" }).click();
      await menu.getByRole("menuitem", { name: "Passage notes" }).click();
      await page.locator(".page-text [contenteditable]:visible h1", { hasText: "What it means" }).waitFor();
      t.assert.equal(await notes(), 0);
      await page.keyboard.type("Seed grows", { delay: 15 });
      await until(async () => (await notes()) === 1, "the note is made with its title");
      const n = (await app.run("note.search", { query: "Seed grows" }))[0];
      t.assert.match((await app.run("note.get", { id: n.id })).body, /# What it means/);

      // Share as a file and take it back in. The system's file dialogs are stood in for.
      await go("#templates");
      const file = join(tmpdir(), `glossa-e2e-${Date.now()}.glossa-template`);
      await page.evaluate((path) => {
        window.go.main.App.SaveFile = async () => path;
        window.go.main.App.PickFile = async () => path;
      }, file);
      const count = async (name) => (await app.run("template.list")).filter((x) => x.name === name).length;
      await root().getByRole("button", { name: "Share My outline as a file" }).click();
      await until(() => existsSync(file), "the template's file is written");
      await root().getByRole("button", { name: "Import a template…" }).click();
      await until(async () => (await count("My outline")) === 2, "the file is imported as a second template");
      const [, copy] = (await app.run("template.list")).filter((x) => x.name === "My outline");
      await app.run("template.delete", { id: copy.id });
      rmSync(file);

      // Delete, and Undo.
      await go("#notes");
      await go("#templates");
      await root().getByRole("button", { name: "Delete My outline" }).click();
      await until(async () => !(await named("My outline")), "deleted");
      await root().getByRole("button", { name: "Undo" }).click();
      await until(() => named("My outline"), "Undo brings it back");
      await t.shot();

      await app.run("template.delete", { id: (await named("My outline")).id });
      await app.run("template.delete", { id: (await named("Passage notes")).id });
      await app.run("note.delete", { id: n.id });
      for (const id of made) await app.run("document.delete", { id });
    },
  },
];
