// A heading is bold by its style, so Bold in a heading is not a mark to switch: the Bold button shows
// as on there (the text is bold), and pressing it, or Ctrl+B, does nothing to heading text. Headings
// keep no bold marks of their own; across a selection that reaches into plain text, Bold changes
// only the plain text (the marks a heading would take are dropped as the text changes).

import { $getSelection, $isRangeSelection, $isTextNode, COMMAND_PRIORITY_HIGH, FORMAT_TEXT_COMMAND, LexicalEditor, LexicalNode, TextNode } from "lexical";
import { $isListItemNode } from "@lexical/list";
import { $isHeadingNode } from "@lexical/rich-text";
import { $findMatchingParent } from "@lexical/utils";
import { $itemLevel } from "./listheading";

// $inHeading says whether a node is in a heading block, or in a list item with a heading format.
export function $inHeading(n: LexicalNode): boolean {
  if ($isHeadingNode(n.getTopLevelElement())) return true;
  const li = $isListItemNode(n) ? n : $findMatchingParent(n, $isListItemNode);
  return $itemLevel(li) > 0;
}

// $selectedText is the text the selection covers (the caret's own node for a caret).
function $selectedText(): LexicalNode[] {
  const s = $getSelection();
  if (!$isRangeSelection(s)) return [];
  return s.isCollapsed() ? [s.anchor.getNode()] : s.getNodes().filter($isTextNode);
}

// $boldShown is what the Bold button shows: on when all the selected text is bold, by a mark or by a heading.
export function $boldShown(): boolean {
  const s = $getSelection();
  if (!$isRangeSelection(s)) return false;
  const nodes = $selectedText();
  if (s.isCollapsed() || nodes.length === 0) return $inHeading(s.anchor.getNode()) || s.hasFormat("bold");
  return nodes.every((n) => $inHeading(n) || (n as TextNode).hasFormat("bold"));
}

export function registerHeadingBold(editor: LexicalEditor): () => void {
  const off = [
    editor.registerCommand(FORMAT_TEXT_COMMAND, (f) => {
      if (f !== "bold") return false;
      const nodes = $selectedText();
      if (nodes.length > 0 && nodes.every($inHeading)) return true;
      // Across plain text and a heading, Lexical turns bold on or off for all of it by what the selection's own format
      // is (the first piece's). Make that the plain text's, so the button turns the plain text on, or off when it is all bold.
      const s = $getSelection();
      if ($isRangeSelection(s) && !s.isCollapsed() && nodes.some($inHeading)) {
        const plainBold = nodes.filter((n) => !$inHeading(n)).every((n) => (n as TextNode).hasFormat("bold"));
        if (s.hasFormat("bold") !== plainBold) s.toggleFormat("bold");
      }
      return false;
    }, COMMAND_PRIORITY_HIGH),
    editor.registerNodeTransform(TextNode, (n) => {
      if (n.hasFormat("bold") && $inHeading(n)) n.toggleFormat("bold");
    }),
  ];
  return () => off.forEach((f) => f());
}
