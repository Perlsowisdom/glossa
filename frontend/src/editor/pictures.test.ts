import { describe, expect, it } from "vitest";
import { $createParagraphNode, $getRoot, createEditor } from "lexical";
import { parseMarkdown, toMarkdown } from "./markdown";
import { fromBlocks, toBlocks } from "./convert";
import { parsePictureLine, placeholder, writePictureLine } from "./pictures";
import { $createPictureNode, $isPictureNode, PictureNode, pictureFiles } from "./picturenode";

const ID = "a".repeat(64);

describe("picture lines", () => {
  it("read and write the line the Go side reads (internal/picture/refs.go)", () => {
    expect(parsePictureLine(`![The map](picture:${ID}?w=480)`)).toEqual({ id: ID, caption: "The map", width: 480 });
    expect(parsePictureLine(`![](picture:${ID})`)).toEqual({ id: ID, caption: "", width: 0 });
    expect(parsePictureLine(`![a \\] b \\\\ c](picture:${ID})`)?.caption).toBe("a ] b \\ c");
    expect(parsePictureLine(`![x](picture:${"z".repeat(64)})`)).toBeNull();
    expect(parsePictureLine(`text ![x](picture:${ID})`)).toBeNull();
    expect(writePictureLine({ id: ID, caption: "a ] b \\ c", width: 0 })).toBe(`![a \\] b \\\\ c](picture:${ID})`);
    expect(writePictureLine({ id: ID, caption: "Two\nlines", width: 480.4 })).toBe(`![Two lines](picture:${ID}?w=480)`);
    expect(placeholder("The map")).toBe("[picture: The map]");
    expect(placeholder("")).toBe("[picture]");
  });

  it("are a block of their own in the Markdown reader and writer", () => {
    const md = `Before\n\n![The map](picture:${ID}?w=300)\n\nAfter`;
    const blocks = parseMarkdown(md);
    expect(blocks.map((b) => b.type)).toEqual(["paragraph", "picture", "paragraph"]);
    expect(toMarkdown(blocks)).toBe(md);
  });
});

describe("the picture node", () => {
  const make = () => createEditor({ nodes: [PictureNode], onError: (e) => { throw e; } });

  it("round trips through the editor's nodes, keeping caption and width", () => {
    const ed = make();
    ed.update(() => {
      const root = $getRoot();
      root.clear();
      fromBlocks(parseMarkdown(`![Diagram](picture:${ID}?w=200)`)).forEach((n) => root.append(n));
      root.append($createParagraphNode());
    }, { discrete: true });
    ed.getEditorState().read(() => {
      const n = $getRoot().getFirstChild();
      expect($isPictureNode(n)).toBe(true);
      expect(toMarkdown(toBlocks($getRoot().getChildren()))).toBe(`![Diagram](picture:${ID}?w=200)\n`);
    });
    ed.update(() => {
      const n = $getRoot().getFirstChild();
      if ($isPictureNode(n)) {
        n.setCaption("New");
        n.setWidth(0);
      }
    }, { discrete: true });
    ed.getEditorState().read(() => {
      expect(toMarkdown(toBlocks([$getRoot().getFirstChild()!]))).toBe(`![New](picture:${ID})`);
      expect($getRoot().getFirstChild()?.getTextContent()).toBe("[picture: New]");
    });
  });

  it("can be created and exported as JSON", () => {
    const ed = make();
    ed.update(() => {
      const n = $createPictureNode(ID, "c", 10);
      expect(n.exportJSON()).toMatchObject({ type: "xg-picture", id: ID, caption: "c", width: 10 });
    }, { discrete: true });
  });

  it("is found among pasted files by type", () => {
    const f = (type: string) => new File(["x"], "f", { type });
    expect(pictureFiles([f("image/png"), f("text/plain"), f("image/svg+xml"), f("image/bmp")]).length).toBe(2);
  });
});
