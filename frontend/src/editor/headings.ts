
import { $addUpdateTag, $getNodeByKey, $getRoot, $isElementNode, $isParagraphNode, $isRootNode, HISTORY_PUSH_TAG, LexicalEditor, LexicalNode } from "lexical";
import { $createHeadingNode, $isHeadingNode } from "@lexical/rich-text";
import { $createListItemNode, $createListNode, $isListItemNode, $isListNode, ListNode } from "@lexical/list";
import { topBlock } from "./common";
import { $headingItems, $itemAtCaret, $itemLevel, $setItemLevel } from "./listheading";
import { type HeadingInfo } from "./types";

// The headings as an outline: reading them, moving a section, changing a level, revealing one.

// headingsOf lists the headings in the order of the text: heading blocks, and list items with a heading format.
export function headingsOf(editor: LexicalEditor): HeadingInfo[] {
  return editor.getEditorState().read(() => $getRoot().getChildren().flatMap((n): HeadingInfo[] => {
    if ($isHeadingNode(n)) return [{ key: n.getKey(), level: Number(n.getTag().slice(1)), text: n.getTextContent() }];
    if ($isListNode(n)) return $headingItems(n).map((x) => ({ key: x.node.getKey(), level: x.level, text: x.node.getTextContent(), inList: true }));
    return [];
  }));
}

export function shiftHeading(editor: LexicalEditor, key: string, by: number) {
  const cur = headingsOf(editor).find((x) => x.key === key);
  if (cur) setHeadingLevel(editor, key, Math.min(3, Math.max(1, cur.level + by)));
}

export function setHeadingLevel(editor: LexicalEditor, key: string, level: number) {
  editor.update(() => {
    const n = $getNodeByKey(key);
    if ($isListItemNode(n) && $itemLevel(n)) {
      $setItemLevel(n, level);
      return;
    }
    if (!n || !$isHeadingNode(n) || n.getTag() === `h${level}`) return;
    const next = $createHeadingNode(`h${level}` as "h2");
    next.append(...n.getChildren());
    n.replace(next);
    next.selectEnd();
  });
}

// A unit is a block of the text a section is cut from: a top-level block, or a list item that holds text
// (a wrapper item, which only holds a nested list, is not one). level is its heading level, 0 for plain.
interface Unit {
  node: LexicalNode;
  level: number;
}

function $units(): Unit[] {
  const out: Unit[] = [];
  const walk = (list: ListNode) => {
    for (const li of list.getChildren()) {
      if (!$isListItemNode(li)) continue;
      const nested = li.getChildren().filter($isListNode);
      if (li.getChildrenSize() !== nested.length) out.push({ node: li, level: $itemLevel(li) });
      nested.forEach(walk);
    }
  };
  for (const n of $getRoot().getChildren()) {
    if ($isListNode(n)) walk(n);
    else out.push({ node: n, level: $isHeadingNode(n) ? Number(n.getTag().slice(1)) : 0 });
  }
  return out;
}

function $rootChild(n: LexicalNode): LexicalNode {
  let cur = n;
  for (let p = cur.getParent(); p && !$isRootNode(p); p = cur.getParent()) cur = p;
  return cur;
}

// $isolate cuts the lists around node so that node begins a top-level block: a list that holds items
// before it is split in two (the second of the same type, numbering going on), up through the nested
// lists. Nothing is created empty, and every item keeps its place in its own nesting.
function $isolate(node: LexicalNode): void {
  let cur = node;
  for (;;) {
    const parent = cur.getParent();
    if (!parent || $isRootNode(parent)) return;
    if (!$isListItemNode(cur) || !$isListNode(parent) || cur.getIndexWithinParent() === 0) {
      cur = parent;
      continue;
    }
    const before = cur.getIndexWithinParent();
    const rest = [cur, ...cur.getNextSiblings()];
    const fresh = $createListNode(parent.getListType(), parent.getStart() + before);
    const holder = parent.getParent();
    if ($isListItemNode(holder)) {
      const wrap = $createListItemNode();
      wrap.append(fresh);
      holder.insertAfter(wrap);
      fresh.append(...rest);
      cur = wrap;
    } else {
      parent.insertAfter(fresh);
      fresh.append(...rest);
      cur = fresh;
    }
  }
}

// moveSection moves the section that starts at the heading key (a heading block or a list item with a
// heading format) before the block or list item beforeKey, or to the end. A section runs to the next
// heading of the same or a higher level, list-item headings counting as headings. A list the section
// starts in, ends in or is moved into is split there: the items before stay in the first list, the moved
// ones go into a list of the same type, the items after stay in a list (Lexical joins lists of one type
// that end up side by side). One undo step.
export function moveSection(editor: LexicalEditor, key: string, beforeKey: string | null) {
  editor.update(() => {
    const units = $units();
    const from = units.findIndex((u) => u.node.getKey() === key);
    if (from < 0 || !units[from].level) return;
    let end = from + 1;
    while (end < units.length && !(units[end].level && units[end].level <= units[from].level)) end++;
    const to = beforeKey ? units.findIndex((u) => u.node.getKey() === beforeKey) : -1;
    const ti = to < 0 ? units.length : to;
    if (ti >= from && ti <= end) return;
    const first = units[from].node;
    const last = units[end]?.node ?? null;
    const target = units[ti]?.node ?? null;
    $isolate(first);
    if (last) $isolate(last);
    if (target) $isolate(target);
    const top = $rootChild(first);
    if ($isListNode(top)) top.setStart(1);
    const after = last ? $rootChild(last) : null;
    const moving: LexicalNode[] = [];
    for (let n: LexicalNode | null = top; n && n.getKey() !== after?.getKey(); n = n.getNextSibling()) moving.push(n);
    const at = target ? $rootChild(target) : null;
    if (at) for (const n of moving) at.insertBefore(n);
    else for (const n of moving) $getRoot().append(n);
    $addUpdateTag(HISTORY_PUSH_TAG);
  });
}

export function addHeading(editor: LexicalEditor, level = 2) {
  editor.update(() => {
    const root = $getRoot();
    const last = root.getLastChild();
    const hd = $createHeadingNode(`h${level}` as "h2");
    if (last && $isParagraphNode(last) && last.getTextContentSize() === 0) last.replace(hd);
    else root.append(hd);
    hd.select();
  });
  editor.focus();
}

export function revealHeading(editor: LexicalEditor, key: string) {
  const el = editor.getElementByKey(key);
  if (!el) return;
  // The caret goes there first, then the heading is scrolled to the top (putting the caret in
  // the text scrolls on its own, which would undo the scroll the other way round).
  editor.update(() => {
    const n = $getNodeByKey(key);
    if (n && $isElementNode(n)) n.selectEnd();
  }, { discrete: true });
  editor.focus();
  requestAnimationFrame(() => el.scrollIntoView({ block: "start", behavior: matchMedia("(prefers-reduced-motion: reduce)").matches ? "auto" : "smooth" }));
  el.classList.remove("rt-flash");
  void el.offsetWidth;
  el.classList.add("rt-flash");
}

// caretHeading is the heading the caret is in or under: the last heading at or before the caret.
export function caretHeading(editor: LexicalEditor): string | null {
  return editor.getEditorState().read(() => {
    const top = topBlock();
    if (!top) return null;
    const item = $itemAtCaret();
    let found: string | null = null;
    for (const n of $getRoot().getChildren()) {
      if ($isHeadingNode(n)) found = n.getKey();
      else if ($isListNode(n)) {
        for (const x of $headingItems(n)) {
          // Items of the caret's own list count up to the caret's item.
          if (n === top && item && !(x.node.getKey() === item.getKey() || x.node.isBefore(item))) break;
          found = x.node.getKey();
        }
      }
      if (n === top) break;
    }
    return found;
  });
}
