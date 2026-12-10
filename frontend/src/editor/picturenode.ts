// A picture block (ADR 0021): the picture, a caption under it that can be typed in, a corner to drag to change its width, and a
// button to remove it. It is a whole block, moved and deleted like the others. While this device does not have the
// picture yet (it is on its way through sync) the block shows "Picture on its way" and fills in when it arrives.

import {
  $applyNodeReplacement, $getNodeByKey, DecoratorNode, type EditorConfig, type LexicalEditor, type LexicalNode, type NodeKey, type SerializedLexicalNode,
  type Spread, $getRoot, $isParagraphNode,
} from "lexical";
import { $caretAfterBlock } from "./nodes";
import { MAX_WIDTH, MIN_WIDTH, placeholder, type PictureHost } from "./pictures";
import { topBlock } from "./common";

type Serialized = Spread<{ id: string; caption: string; width: number }, SerializedLexicalNode>;

const hosts = new WeakMap<LexicalEditor, PictureHost>();
export function setPictureHost(editor: LexicalEditor, host: PictureHost | undefined): void {
  if (host) hosts.set(editor, host);
  else hosts.delete(editor);
}

// How often a block that is waiting for its picture looks again (a sync that brings it also asks at once).
const WAIT_MS = 4000;

export class PictureNode extends DecoratorNode<null> {
  __id: string;
  __caption: string;
  __width: number;

  static getType(): string {
    return "xg-picture";
  }
  static clone(n: PictureNode): PictureNode {
    return new PictureNode(n.__id, n.__caption, n.__width, n.__key);
  }
  static importJSON(j: Serialized): PictureNode {
    return $createPictureNode(j.id, j.caption, j.width);
  }
  constructor(id = "", caption = "", width = 0, key?: NodeKey) {
    super(key);
    this.__id = id;
    this.__caption = caption;
    this.__width = width;
  }
  exportJSON(): Serialized {
    return { type: "xg-picture", version: 1, id: this.getId(), caption: this.getCaption(), width: this.getWidth() };
  }
  getId(): string {
    return this.getLatest().__id;
  }
  getCaption(): string {
    return this.getLatest().__caption;
  }
  getWidth(): number {
    return this.getLatest().__width;
  }
  setCaption(c: string): void {
    this.getWritable().__caption = c;
  }
  setWidth(w: number): void {
    this.getWritable().__width = w;
  }
  getTextContent(): string {
    return placeholder(this.getCaption());
  }
  createDOM(_config: EditorConfig, editor: LexicalEditor): HTMLElement {
    return buildBlock(editor, this.__key, this.__id, this.__caption, this.__width);
  }
  updateDOM(prev: PictureNode, dom: HTMLElement): boolean {
    if (prev.__id !== this.__id) return true;
    const img = dom.querySelector<HTMLElement>(".picture-frame");
    if (img) img.style.width = this.__width ? `${this.__width}px` : "";
    const cap = dom.querySelector<HTMLInputElement>(".picture-caption");
    // Undo and redo bring back another caption; typing in the box has already set this one.
    if (cap && cap.value !== this.__caption && dom.ownerDocument.activeElement !== cap) cap.value = this.__caption;
    return false;
  }
  isInline(): false {
    return false;
  }
  decorate(): null {
    return null;
  }
}

export function $createPictureNode(id: string, caption = "", width = 0): PictureNode {
  return $applyNodeReplacement(new PictureNode(id, caption, width));
}

export function $isPictureNode(n: LexicalNode | null | undefined): n is PictureNode {
  return n instanceof PictureNode;
}

// insertPicture puts a picture after the caret's block (in place of it when it is empty), with the caret on the line below.
export function insertPicture(editor: LexicalEditor, id: string, caption = ""): void {
  editor.update(() => {
    const b = topBlock();
    const n = $createPictureNode(id, caption, 0);
    if (!b) {
      $getRoot().append(n);
      $caretAfterBlock(n.getKey());
      return;
    }
    if ($isParagraphNode(b) && b.getTextContentSize() === 0) b.replace(n);
    else b.insertAfter(n);
    $caretAfterBlock(n.getKey());
  });
  editor.focus();
}

function buildBlock(editor: LexicalEditor, key: NodeKey, id: string, caption: string, width: number): HTMLElement {
  const doc = editor.getRootElement()?.ownerDocument ?? document;
  const el = doc.createElement("figure");
  el.className = "picture-block";
  el.contentEditable = "false";
  el.dataset.picture = id;

  const frame = doc.createElement("div");
  frame.className = "picture-frame";
  if (width) frame.style.width = `${width}px`;
  const wait = doc.createElement("div");
  wait.className = "picture-wait";
  wait.setAttribute("role", "img");
  wait.setAttribute("aria-label", "Picture on its way");
  wait.textContent = "Picture on its way";
  frame.append(wait);

  const grip = doc.createElement("span");
  grip.className = "picture-grip";
  grip.title = "Drag to change the width";
  grip.setAttribute("role", "slider");
  grip.setAttribute("aria-label", "Picture width");
  grip.setAttribute("aria-valuemin", String(MIN_WIDTH));
  grip.tabIndex = 0;
  frame.append(grip);

  const remove = doc.createElement("button");
  remove.type = "button";
  remove.className = "picture-remove";
  remove.title = "Remove this picture";
  remove.setAttribute("aria-label", "Remove this picture");
  remove.textContent = "×";
  remove.addEventListener("mousedown", (e) => e.preventDefault());
  remove.addEventListener("click", () => editor.update(() => $getNodeByKey(key)?.remove()));
  frame.append(remove);

  const cap = doc.createElement("input");
  cap.type = "text";
  cap.className = "picture-caption";
  cap.placeholder = "Add a caption";
  cap.setAttribute("aria-label", "Picture caption");
  cap.value = caption;
  cap.addEventListener("input", () => editor.update(() => {
    const n = $getNodeByKey(key);
    if ($isPictureNode(n)) n.setCaption(cap.value);
  }));
  // Enter leaves the box for the line below; the box is not a place for line breaks.
  cap.addEventListener("keydown", (e) => {
    e.stopPropagation();
    if (e.key === "Enter" || e.key === "Escape") {
      e.preventDefault();
      editor.update(() => $caretAfterBlock(key));
      editor.focus();
    }
  });
  for (const t of ["keyup", "keypress", "beforeinput", "paste", "copy", "cut"] as const) cap.addEventListener(t, (e) => e.stopPropagation());
  el.append(frame, cap);

  // A click on the picture itself puts the caret on the line after it (typing on a block does nothing).
  el.addEventListener("mousedown", (e) => {
    const t = e.target as Element;
    if (t.closest("button, input, .picture-grip") || e.button !== 0) return;
    e.preventDefault();
    editor.update(() => $caretAfterBlock(key));
    editor.focus();
  });

  resizing(editor, key, frame, grip);
  show(editor, el, frame, wait, id);
  return el;
}

// Draw the picture, or wait for it.
function show(editor: LexicalEditor, el: HTMLElement, frame: HTMLElement, wait: HTMLElement, id: string): void {
  const host = hosts.get(editor);
  if (!host) return;
  let timer = 0;
  const look = async () => {
    window.clearTimeout(timer);
    let got: Awaited<ReturnType<PictureHost["load"]>> = null;
    try {
      got = await host.load(id);
    } catch {
      got = null;
    }
    if (got?.url) {
      const img = frame.ownerDocument.createElement("img");
      img.className = "picture-img";
      img.src = got.url;
      img.alt = "";
      img.draggable = false;
      if (got.width && got.height) img.style.aspectRatio = `${got.width} / ${got.height}`;
      wait.replaceWith(img);
      frame.classList.remove("picture-waiting");
      return;
    }
    frame.classList.add("picture-waiting");
    if (!el.isConnected && el.dataset.seen) return; // the block has gone
    el.dataset.seen = "1";
    timer = window.setTimeout(() => void look(), WAIT_MS);
  };
  void look();
  // A sync that has just finished asks at once.
  const onSynced = () => {
    if (!el.isConnected) window.removeEventListener(SYNCED, onSynced);
    else if (frame.classList.contains("picture-waiting")) void look();
  };
  window.addEventListener(SYNCED, onSynced);
}

// The page dispatches this on window when a sync has finished.
export const SYNCED = "glossa:synced";

// resizing: dragging the corner changes the width; it is saved when the button goes up.
function resizing(editor: LexicalEditor, key: NodeKey, frame: HTMLElement, grip: HTMLElement): void {
  const set = (w: number) => {
    const max = Math.min(MAX_WIDTH, Math.max(MIN_WIDTH, Math.floor(frame.parentElement?.clientWidth || MAX_WIDTH)));
    return Math.round(Math.min(max, Math.max(MIN_WIDTH, w)));
  };
  const commit = (w: number) => editor.update(() => {
    const n = $getNodeByKey(key);
    if ($isPictureNode(n)) n.setWidth(w);
  });
  grip.addEventListener("pointerdown", (e) => {
    if (e.button !== 0) return;
    e.preventDefault();
    e.stopPropagation();
    grip.setPointerCapture(e.pointerId);
    const x0 = e.clientX;
    const w0 = frame.getBoundingClientRect().width;
    let w = w0;
    const move = (m: PointerEvent) => {
      w = set(w0 + (m.clientX - x0));
      frame.style.width = `${w}px`;
    };
    const up = () => {
      grip.removeEventListener("pointermove", move);
      grip.removeEventListener("pointerup", up);
      grip.removeEventListener("pointercancel", up);
      if (Math.abs(w - w0) >= 1) commit(w);
    };
    grip.addEventListener("pointermove", move);
    grip.addEventListener("pointerup", up);
    grip.addEventListener("pointercancel", up);
  });
  // The keyboard changes the width too.
  grip.addEventListener("keydown", (e) => {
    if (e.key !== "ArrowLeft" && e.key !== "ArrowRight") return;
    e.preventDefault();
    e.stopPropagation();
    const w = set(frame.getBoundingClientRect().width + (e.key === "ArrowRight" ? 20 : -20));
    frame.style.width = `${w}px`;
    commit(w);
  });
}

// pictureFiles are the picture files among a paste's or a drop's files.
export function pictureFiles(files: FileList | File[] | null | undefined): File[] {
  return [...(files ?? [])].filter((f) => /^image\/(png|jpeg|gif|webp|svg\+xml)$/.test(f.type));
}
