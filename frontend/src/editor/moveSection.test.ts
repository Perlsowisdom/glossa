import { describe, expect, it } from "vitest";
import { $createParagraphNode, $createTextNode, $getRoot, createEditor, UNDO_COMMAND, type LexicalEditor, type LexicalNode } from "lexical";
import { $createListItemNode, $createListNode, $isListItemNode, $isListNode, ListItemNode, ListNode } from "@lexical/list";
import { $createHeadingNode, $isHeadingNode, HeadingNode, registerRichText } from "@lexical/rich-text";
import { createEmptyHistoryState, registerHistory } from "@lexical/history";
import { moveSection } from "./headings";
import { $itemLevel, $setItemLevel } from "./listheading";

// A document is a list of blocks: "## Title" is a heading, other text a paragraph; a list holds items
// ("2:Title" is an item with heading level 2) and nested lists.
type Spec = string | { list: "number" | "bullet"; items: (string | Spec)[] };

function make(): LexicalEditor {
  const ed = createEditor({ nodes: [ListNode, ListItemNode, HeadingNode], onError: (e) => { throw e; } });
  registerRichText(ed);
  registerHistory(ed, createEmptyHistoryState(), 0);
  return ed;
}

// "## x" is a heading block, "p x" a paragraph; in a list "2:x" is an item with that heading level.
function $build(spec: Spec): LexicalNode {
  if (typeof spec === "string") {
    const m = /^(#{1,3}) (.*)$/.exec(spec);
    if (m) {
      const h = $createHeadingNode(`h${m[1].length}` as "h1");
      h.append($createTextNode(m[2]));
      return h;
    }
    const p = $createParagraphNode();
    p.append($createTextNode(spec));
    return p;
  }
  const list = $createListNode(spec.list);
  for (const it of spec.items) {
    if (typeof it === "string") {
      const m = /^(\d):(.*)$/.exec(it);
      const li = $createListItemNode();
      li.append($createTextNode(m ? m[2] : it));
      if (m) $setItemLevel(li, Number(m[1]));
      list.append(li);
    } else {
      const wrap = $createListItemNode();
      wrap.append($build(it));
      list.append(wrap);
    }
  }
  return list;
}

function load(ed: LexicalEditor, specs: Spec[]) {
  ed.update(() => {
    $getRoot().clear();
    $getRoot().append(...specs.map($build));
  }, { discrete: true });
}

// shape writes the document as text: "## x", "ol[a | 2:b | ul[c]]".
function shape(ed: LexicalEditor): string[] {
  return ed.getEditorState().read(() => {
    const one = (n: LexicalNode): string => {
      if ($isHeadingNode(n)) return `${"#".repeat(Number(n.getTag().slice(1)))} ${n.getTextContent()}`;
      if ($isListNode(n)) return `${n.getListType() === "number" ? "ol" : "ul"}[${n.getChildren().map(one).join(" | ")}]`;
      if ($isListItemNode(n)) {
        const nested = n.getChildren().filter($isListNode);
        if (nested.length === n.getChildrenSize()) return nested.map(one).join("");
        return ($itemLevel(n) ? `${$itemLevel(n)}:` : "") + n.getTextContent();
      }
      return n.getTextContent();
    };
    return $getRoot().getChildren().map(one);
  });
}

const key = (ed: LexicalEditor, text: string): string => ed.getEditorState().read(() => {
  const find = (n: LexicalNode): LexicalNode | null => {
    if (($isHeadingNode(n) || $isListItemNode(n)) && n.getChildren().some((c) => !$isListNode(c)) && n.getTextContent() === text) return n;
    for (const c of ("getChildren" in n ? (n as unknown as { getChildren(): LexicalNode[] }).getChildren() : [])) {
      const r = find(c);
      if (r) return r;
    }
    return null;
  };
  const n = find($getRoot());
  if (!n) throw new Error(`no ${text}`);
  return n.getKey();
});
const flush = () => new Promise((r) => setTimeout(r, 5));
async function move(ed: LexicalEditor, k: string, before: string | null) {
  moveSection(ed, k, before);
  await flush();
}

describe("moveSection", () => {
  it("moves a top-level section as before", async () => {
    const ed = make();
    load(ed, ["## A", "a text", "## B", "b text", "## C"]);
    await move(ed, key(ed, "C"), key(ed, "A"));
    expect(shape(ed)).toEqual(["## C", "## A", "a text", "## B", "b text"]);
    await move(ed, key(ed, "A"), null);
    expect(shape(ed)).toEqual(["## C", "## B", "b text", "## A", "a text"]);
  });

  it("moves a list-item heading before a top-level heading, with the items under it", async () => {
    const ed = make();
    load(ed, ["## Top", { list: "number", items: ["one", "2:Two", "two text", "three", "2:Four", "four text"] }, "## End"]);
    await move(ed, key(ed, "Two"), key(ed, "Top"));
    // The items before and after the section are one list again.
    expect(shape(ed)).toEqual(["ol[2:Two | two text | three]", "## Top", "ol[one | 2:Four | four text]", "## End"]);
  });

  it("splits a list when a top-level section is moved into it", async () => {
    const ed = make();
    load(ed, ["## A", "a text", "## B", "b text", { list: "number", items: ["pre", "post"] }]);
    await move(ed, key(ed, "A"), key(ed, "post"));
    expect(shape(ed)).toEqual(["## B", "b text", "ol[pre]", "## A", "a text", "ol[post]"]);
    expect(ed.getEditorState().read(() => ($getRoot().getChildren()[5] as ListNode).getStart())).toBe(2);
  });

  it("takes the part of a list up to a heading along with a section moved past it", async () => {
    const ed = make();
    load(ed, ["## A", "a text", { list: "bullet", items: ["pre", "1:Big", "big text"] }, "## B"]);
    await move(ed, key(ed, "A"), null);
    expect(shape(ed)).toEqual(["ul[1:Big | big text]", "## B", "## A", "a text", "ul[pre]"]);
  });

  it("keeps a bigger section whole when it holds a list with headings", async () => {
    const ed = make();
    load(ed, ["# A", "a text", { list: "number", items: ["2:X", "x text"] }, "# B"]);
    await move(ed, key(ed, "A"), null);
    expect(shape(ed)).toEqual(["# B", "# A", "a text", "ol[2:X | x text]"]);
  });

  it("moves a section from one list into another list's place", async () => {
    const ed = make();
    load(ed, [{ list: "bullet", items: ["2:P", "p text", "2:Q", "q text"] }, { list: "number", items: ["o1", "2:R", "r text"] }]);
    await move(ed, key(ed, "P"), key(ed, "R"));
    expect(shape(ed)).toEqual(["ul[2:Q | q text]", "ol[o1]", "ul[2:P | p text]", "ol[2:R | r text]"]);
  });

  it("keeps nested lists nested", async () => {
    const ed = make();
    load(ed, [{ list: "number", items: ["a", "2:B", { list: "bullet", items: ["3:Sub", "sub text"] }, "2:D"] }]);
    await move(ed, key(ed, "Sub"), key(ed, "a"));
    expect(shape(ed)).toEqual(["ol[ul[3:Sub | sub text] | a | 2:B | 2:D]"]);
  });

  it("leaves a move into the section itself alone, and undoes a move in one step", async () => {
    const ed = make();
    load(ed, [{ list: "number", items: ["one", "2:Two", "two text", "2:Three", "three text"] }, "## End"]);
    const before = shape(ed);
    await move(ed, key(ed, "Two"), key(ed, "two text"));
    await move(ed, key(ed, "Two"), key(ed, "Three"));
    expect(shape(ed)).toEqual(before);
    await move(ed, key(ed, "Three"), key(ed, "Two"));
    expect(shape(ed)).toEqual(["ol[one | 2:Three | three text | 2:Two | two text]", "## End"]);
    ed.dispatchCommand(UNDO_COMMAND, undefined);
    await flush();
    expect(shape(ed)).toEqual(before);
  });
});
