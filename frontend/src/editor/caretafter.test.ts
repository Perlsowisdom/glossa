import { describe, expect, it } from "vitest";
import { $getRoot, $getSelection, $isRangeSelection, createEditor } from "lexical";
import { $caretAfterBlock, $createVerseQuoteNode, VerseQuoteNode } from "./nodes";

function make() {
  return createEditor({ nodes: [VerseQuoteNode], onError: (e) => { throw e; } });
}

describe("caret after a verse quote", () => {
  it("adds a line when the quote is last", () => {
    const ed = make();
    ed.update(() => {
      const q = $createVerseQuoteNode(["x", "— Y"]);
      $getRoot().append(q);
      $caretAfterBlock(q.getKey());
    }, { discrete: true });
    ed.getEditorState().read(() => {
      expect($getRoot().getChildrenSize()).toBe(2);
      expect($getRoot().getLastChild()?.getType()).toBe("paragraph");
      expect($isRangeSelection($getSelection())).toBe(true);
    });
  });
});
