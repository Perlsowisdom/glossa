import { describe, expect, it } from "vitest";
import { $createParagraphNode, $createTextNode, $getRoot, $getSelection, $isRangeSelection, createEditor, type LexicalEditor } from "lexical";
import { $createListItemNode, $createListNode, $isListItemNode, ListItemNode, ListNode } from "@lexical/list";
import { $isHeadingNode, HeadingNode, registerRichText } from "@lexical/rich-text";
import { HEADING, registerMarkdownShortcuts } from "@lexical/markdown";
import { UNDO_COMMAND } from "lexical";
import { createEmptyHistoryState, registerHistory } from "@lexical/history";
import { $itemLevel, registerListHeadingShortcut } from "./listheading";

function make(): LexicalEditor {
  const ed = createEditor({ nodes: [ListNode, ListItemNode, HeadingNode], onError: (e) => { throw e; } });
  registerRichText(ed);
  registerMarkdownShortcuts(ed, [HEADING]);
  registerListHeadingShortcut(ed);
  registerHistory(ed, createEmptyHistoryState(), 0);
  return ed;
}

// typeInto puts the caret in the first text of a block and types the text (one update per character).
async function typeInto(ed: LexicalEditor, text: string) {
  for (const ch of text) {
    ed.update(() => {
      const s = $getSelection();
      if ($isRangeSelection(s)) s.insertText(ch);
    }, { discrete: true });
    await Promise.resolve(); // the shortcut runs in a follow-up update
    await new Promise((r) => setTimeout(r, 0));
  }
}

describe("## in a list item", () => {
  it("makes a numbered item a medium heading and keeps it in the list", async () => {
    const ed = make();
    ed.update(() => {
      const list = $createListNode("number");
      const a = $createListItemNode();
      a.append($createTextNode("one"));
      const b = $createListItemNode();
      list.append(a, b);
      $getRoot().append(list);
      b.select();
    }, { discrete: true });
    await typeInto(ed, "## ");
    await typeInto(ed, "Two");
    ed.getEditorState().read(() => {
      const list = $getRoot().getFirstChild() as ListNode;
      expect(list.getListType()).toBe("number");
      const items = list.getChildren().filter($isListItemNode);
      expect(items.map((i) => i.getTextContent())).toEqual(["one", "Two"]);
      expect(items.map((i) => $itemLevel(i))).toEqual([0, 2]);
      expect($getRoot().getChildrenSize()).toBe(1);
    });
  });
  it("gives the typed marks back on undo", async () => {
    const ed = make();
    ed.update(() => {
      const list = $createListNode("bullet");
      const a = $createListItemNode();
      list.append(a);
      $getRoot().append(list);
      a.select();
    }, { discrete: true });
    await typeInto(ed, "## ");
    const first = () => ed.getEditorState().read(() => {
      const li = ($getRoot().getFirstChild() as ListNode).getFirstChild();
      return [$itemLevel(li), li?.getTextContent()];
    });
    expect(first()).toEqual([2, ""]);
    ed.dispatchCommand(UNDO_COMMAND, undefined);
    await new Promise((r) => setTimeout(r, 0));
    expect(first()).toEqual([0, "## "]);
  });
  it("still makes a heading block of ## in a paragraph", async () => {
    const ed = make();
    ed.update(() => {
      const p = $createParagraphNode();
      $getRoot().append(p);
      p.select();
    }, { discrete: true });
    await typeInto(ed, "## ");
    await typeInto(ed, "Title");
    ed.getEditorState().read(() => {
      const h = $getRoot().getFirstChild();
      expect($isHeadingNode(h) && h.getTag()).toBe("h2");
      expect(h?.getTextContent()).toBe("Title");
    });
  });
});
