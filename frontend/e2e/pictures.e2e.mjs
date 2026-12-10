import { existsSync, readdirSync, readFileSync, writeFileSync } from "node:fs";
import { dirname, join } from "node:path";
import { deflateSync } from "node:zlib";

// T72: pictures in notes and sermons (ADR 0021), in the scratch library: insert with the file picker and by paste,
// resize, caption, reload, export to Markdown, delete to the bin and back, and the placeholder for a picture that has not arrived.

function crc(buf) {
  let c, crcv = 0xffffffff;
  for (const b of buf) {
    c = (crcv ^ b) & 0xff;
    for (let k = 0; k < 8; k++) c = c & 1 ? 0xedb88320 ^ (c >>> 1) : c >>> 1;
    crcv = (crcv >>> 8) ^ c;
  }
  return (crcv ^ 0xffffffff) >>> 0;
}
const chunk = (type, data) => {
  const len = Buffer.alloc(4);
  len.writeUInt32BE(data.length);
  const td = Buffer.concat([Buffer.from(type), data]);
  const c = Buffer.alloc(4);
  c.writeUInt32BE(crc(td));
  return Buffer.concat([len, td, c]);
};
// A small diagram as a PNG: boxes in a colour on a pale ground.
export function png(w, h, [r, g, b]) {
  const raw = Buffer.alloc((w * 3 + 1) * h);
  for (let y = 0; y < h; y++) {
    raw[y * (w * 3 + 1)] = 0;
    for (let x = 0; x < w; x++) {
      const box = (x % 80 > 12 && x % 80 < 68 && y > 30 && y < h - 30) || Math.abs(y - h / 2) < 2;
      const o = y * (w * 3 + 1) + 1 + x * 3;
      raw[o] = box ? r : 245; raw[o + 1] = box ? g : 240; raw[o + 2] = box ? b : 230;
    }
  }
  const ihdr = Buffer.alloc(13);
  ihdr.writeUInt32BE(w, 0); ihdr.writeUInt32BE(h, 4); ihdr[8] = 8; ihdr[9] = 2;
  return Buffer.concat([Buffer.from([137, 80, 78, 71, 13, 10, 26, 10]), chunk("IHDR", ihdr), chunk("IDAT", deflateSync(raw)), chunk("IEND", Buffer.alloc(0))]);
}

const shared = {};
const root = (t) => t.root;
const lines = (md) => [...md.matchAll(/^!\[(.*)\]\(picture:([0-9a-f]{64})(?:\?w=(\d+))?\)$/gm)].map((m) => ({ caption: m[1], id: m[2], width: m[3] ? Number(m[3]) : 0 }));
const pickWith = (t, path) => t.page.evaluate((p) => { window.go.main.App.PickPicture = async () => p; }, path);
const theme = (t, v) => t.page.evaluate((v) => { if (v === "system") delete document.documentElement.dataset.theme; else document.documentElement.dataset.theme = v; }, v);
const pasteImage = (t, bytes, name) => t.page.evaluate(async ({ root, b64, name }) => {
  const bin = atob(b64);
  const arr = Uint8Array.from(bin, (c) => c.charCodeAt(0));
  const dt = new DataTransfer();
  dt.items.add(new File([arr], name, { type: "image/png" }));
  const el = document.querySelector(`${root} .rich-text`);
  el.focus();
  el.dispatchEvent(new ClipboardEvent("paste", { clipboardData: dt, bubbles: true, cancelable: true }));
}, { root: t.root, b64: bytes.toString("base64"), name });
const imgsLoaded = (t, n) => t.page.waitForFunction(([root, n]) => {
  const imgs = [...document.querySelectorAll(`${root} .picture-block img.picture-img`)];
  return imgs.length === n && imgs.every((i) => i.complete && i.naturalWidth > 0);
}, [t.root, n], { timeout: 15000 });

export default [
  {
    row: "Pictures: the Picture button opens the file picker and puts the picture in a note, with a caption and a width dragged from its corner",
    shot: "t72-01-note-light.png",
    async run(t) {
      const { page, app } = t;
      const dir = dirname(app.library);
      shared.red = join(dir, "t72-plan.png");
      shared.blue = join(dir, "t72-cross.png");
      writeFileSync(shared.red, png(480, 240, [170, 70, 40]));
      writeFileSync(shared.blue, png(400, 200, [40, 90, 170]));
      const n = await t.openNote("Notes on the plan of salvation", "T72 pictures");
      shared.note = n.id;
      await t.focusEnd();
      await t.press("Enter");
      await pickWith(t, shared.red);
      await page.click(`${t.root} [data-tool=picture]`);
      await imgsLoaded(t, 1);
      // caption
      await page.fill(`${t.root} .picture-caption`, "The plan of salvation");
      // resize by dragging the corner
      const frame = await page.locator(`${t.root} .picture-frame`).boundingBox();
      await page.hover(`${t.root} .picture-frame`);
      const grip = await page.locator(`${t.root} .picture-grip`).boundingBox();
      const before = frame.width;
      await page.mouse.move(grip.x + grip.width / 2, grip.y + grip.height / 2);
      await page.mouse.down();
      await page.mouse.move(grip.x + grip.width / 2 - 120, grip.y + 5, { steps: 8 });
      await page.mouse.up();
      await page.waitForTimeout(300);
      const after = (await page.locator(`${t.root} .picture-frame`).boundingBox()).width;
      t.assert.ok(Math.abs(before - after - 120) < 6, `the width changed by the drag: ${before} -> ${after}`);
      const md = await t.saved();
      const l = lines(md);
      t.assert.equal(l.length, 1, md);
      t.assert.equal(l[0].caption, "The plan of salvation");
      t.assert.ok(Math.abs(l[0].width - after) < 3, `the width is stored: ${JSON.stringify(l[0])} vs ${after}`);
      shared.firstId = l[0].id;
      await page.mouse.move(5, 5);
      await theme(t, "light");
      await t.shot("t72-01-note-light.png");
      await theme(t, "dark");
      await t.shot("t72-02-note-dark.png");
      await theme(t, "system");
    },
  },
  {
    row: "Pictures: pasting an image keeps it; the same picture pasted twice is one picture; the slash menu offers Picture",
    shot: "t72-05-pasted.png",
    async run(t) {
      const { page, app } = t;
      await t.openNote("Pasted pictures", "T72 paste");
      await t.focusEnd();
      await t.press("Enter");
      const b = png(400, 200, [40, 90, 170]);
      await pasteImage(t, b, "image.png");
      await imgsLoaded(t, 1);
      await t.press("Enter");
      await pasteImage(t, b, "image.png");
      await imgsLoaded(t, 2);
      const l = lines(await t.saved());
      t.assert.equal(l.length, 2);
      t.assert.equal(l[0].id, l[1].id, "the same bytes are the same picture");
      // the slash menu
      await t.focusEnd();
      await t.press("Enter");
      await pickWith(t, shared.blue);
      await t.type("/pic");
      await page.waitForSelector(".slash-menu:not([hidden])", { timeout: 5000 });
      await t.press("Enter");
      await imgsLoaded(t, 3);
      t.assert.equal(lines(await t.saved()).length, 3);
      await t.shot("t72-05-pasted.png");
    },
  },
  {
    row: "Pictures: after a reload the picture, caption and width are there, and a picture can be removed",
    shot: "t72-06-reloaded.png",
    async run(t) {
      const { page } = t;
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, shared.note);
      await t.current(".note-page");
      await page.reload();
      await page.waitForSelector(".shell", { timeout: 30000 });
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, shared.note);
      await t.current(".note-page");
      t.id = shared.note;
      await imgsLoaded(t, 1);
      t.assert.equal(await page.inputValue(`${t.root} .picture-caption`), "The plan of salvation");
      const w = (await page.locator(`${t.root} .picture-frame`).boundingBox()).width;
      const stored = lines((await t.app.run("note.get", { id: shared.note })).body)[0].width;
      t.assert.ok(Math.abs(w - stored) < 3, `${w} vs ${stored}`);
      await t.shot("t72-06-reloaded.png");
      // remove it with its button, then put the text back
      const body = (await t.app.run("note.get", { id: shared.note })).body;
      await page.hover(`${t.root} .picture-frame`);
      await page.click(`${t.root} .picture-remove`);
      t.assert.equal(lines(await t.saved()).length, 0);
      await t.app.run("note.update", { id: shared.note, title: "T72 pictures", body });
    },
  },
  {
    row: "Pictures: Markdown export writes the pictures next to the file; delete to the bin and back keeps the picture",
    shot: "t72-07-restored.png",
    async run(t) {
      const { page, app } = t;
      const dir = dirname(app.library);
      const out = join(dir, "t72-export.md");
      const made = await app.run("export.make", { sources: [{ kind: "note", id: shared.note }], format: "md", replace: true, path: out });
      const md = readFileSync(made.path, "utf8");
      const folder = made.path.replace(/\.md$/, " pictures");
      t.assert.ok(/!\[The plan of salvation\]\(.*pictures\/[0-9a-f]{12}\.png\)/.test(md.replace(/%20/g, " ")), md);
      t.assert.ok(existsSync(folder) && readdirSync(folder).some((f) => f.endsWith(".png")), "the picture file beside the export");
      // to the bin and back
      await app.run("note.delete", { id: shared.note });
      const got = await app.run("picture.get", { id: shared.firstId });
      t.assert.equal(got.present, true, "a picture a note in the bin uses is kept");
      await app.run("bin.restore", { kind: "note", id: shared.note });
      await t.settled();
      await page.evaluate((id) => { location.hash = `#notes/note/${id}`; }, shared.note);
      await t.current(".note-page");
      await imgsLoaded(t, 1);
      await t.shot("t72-07-restored.png");
    },
  },
  {
    row: "Pictures: a picture that has not arrived shows Picture on its way",
    shot: "t72-03-placeholder-light.png",
    async run(t) {
      const { page } = t;
      const missing = "c".repeat(64);
      await t.openNote(`Waiting for a picture\n\n![A map from the other computer](picture:${missing}?w=360)\n\nMore text`, "T72 placeholder");
      await page.waitForSelector(`${t.root} .picture-wait`);
      t.assert.ok((await page.locator(`${t.root} .picture-wait`).innerText()).includes("Picture on its way"));
      t.assert.equal(await page.inputValue(`${t.root} .picture-caption`), "A map from the other computer");
      await theme(t, "light");
      await t.shot("t72-03-placeholder-light.png");
      await theme(t, "dark");
      await t.shot("t72-04-placeholder-dark.png");
      await theme(t, "system");
    },
  },
];
