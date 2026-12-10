// A list item can take a heading format, as in Word and Google Docs: a numbered list of medium headings
// keeps its numbers and shows in the table of contents. The level is node state on the list item
// (0 is a plain item); the heading look is drawn by a data attribute on the item's element (style.css).
// In Markdown it is a heading right after the marker: "1. ## Title" (markdown.ts).

import { $getNodeByKey, $getSelection, $getState, $isElementNode, $isRangeSelection, $setState, createState, LexicalEditor, LexicalNode } from "lexical";
import { $isListItemNode, $isListNode, ListItemNode } from "@lexical/list";
import { $findMatchingParent } from "@lexical/utils";

export const itemHeading = createState("itemHeading", {
  parse: (v) => (typeof v === "number" && Number.isInteger(v) && v >= 1 && v <= 6 ? v : 0),
});

// $itemLevel is a list item's heading level, 0 for a plain item.
export function $itemLevel(n: LexicalNode | null | undefined): number {
  return $isListItemNode(n) ? $getState(n, itemHeading) : 0;
}

export function $setItemLevel(n: ListItemNode, level: number): void {
  $setState(n, itemHeading, level);
}

// $selectedItems are the list items the selection touches (those holding text, not a wrapper of a nested list).
export function $selectedItems(): ListItemNode[] {
  const s = $getSelection();
  if (!$isRangeSelection(s)) return [];
  const out = new Set<ListItemNode>();
  for (const n of s.getNodes()) {
    const li = $isListItemNode(n) ? n : $findMatchingParent(n, $isListItemNode);
    if ($isListItemNode(li) && !isWrapper(li)) out.add(li);
  }
  return [...out];
}

// A wrapper holds only a nested list.
function isWrapper(li: ListItemNode): boolean {
  const first = li.getFirstChild();
  return li.getChildrenSize() === 1 && $isListNode(first);
}

// $itemAtCaret is the list item holding the caret, if any.
export function $itemAtCaret(): ListItemNode | null {
  const s = $getSelection();
  if (!$isRangeSelection(s)) return null;
  const n = s.anchor.getNode();
  const li = $isListItemNode(n) ? n : $findMatchingParent(n, $isListItemNode);
  return $isListItemNode(li) ? li : null;
}

// $headingItems are the list items with a heading level, in the order of the text.
export function $headingItems(root: LexicalNode): { node: ListItemNode; level: number }[] {
  const out: { node: ListItemNode; level: number }[] = [];
  const walk = (n: LexicalNode) => {
    if (!$isElementNode(n)) return;
    if ($isListItemNode(n)) {
      const level = $itemLevel(n);
      if (level) out.push({ node: n, level });
    }
    n.getChildren().forEach(walk);
  };
  walk(root);
  return out;
}

// registerListHeadings keeps each item's data-hl attribute in step with its level.
export function registerListHeadings(editor: LexicalEditor): () => void {
  const paint = (key: string) => {
    const el = editor.getElementByKey(key);
    if (!el) return;
    const level = editor.getEditorState().read(() => $itemLevel($getNodeByKey(key)));
    if (level) el.dataset.hl = String(level);
    else delete el.dataset.hl;
  };
  return editor.registerMutationListener(ListItemNode, (muts) => {
    for (const [key, kind] of muts) if (kind !== "destroyed") paint(key);
  });
}
