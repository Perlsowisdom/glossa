// The assistant's words and the pure parts of its chat: splitting a reply into text and drafts,
// and turning the Bible references found in it into links the chat shows as verse chips.

export interface Preset {
  id: string;
  label: string;
  base_url: string;
  local: boolean;
  needs_key: boolean;
  cli?: boolean; // a command-line tool on this computer (Claude Code, Codex)
}

// A command-line tool, found or not (assistant.cli.detect).
export interface CLIInfo {
  id: string;
  label: string;
  found: boolean;
  path?: string;
  version?: string;
  install_url: string;
}

// Whether a command-line tool is installed and signed in (assistant.cli.status).
export interface CLIStatus {
  id: string;
  label: string;
  installed: boolean;
  signedIn: boolean;
  account?: string;
  plan?: string;
  method?: string;
  install_url?: string;
}

export interface AssistantConfig {
  provider: string;
  label?: string;
  base_url?: string;
  model?: string;
  local: boolean;
  key_saved: boolean;
  needs_key: boolean;
  confirmed: boolean;
  presets: Preset[];
}

export interface ToolLine {
  id: string;
  name: string;
  args: string;
  label: string;
  content?: string;
  notice?: string;
}

export interface AssistantEvent {
  conversation_id: string;
  type: "start" | "text" | "tool" | "tool_done" | "done" | "error";
  text?: string;
  tool?: ToolLine;
  error?: string;
}

// The chips of Settings â†’ Your data â†’ Assistant model, in two groups.
export const ONLINE_CHOICES = ["claude", "openai", "gemini", "openrouter"];
export const LOCAL_CHOICES = ["claude-code", "codex", "local"];

export function providerLine(c: AssistantConfig): string {
  if (c.provider === "off" || !c.label) return "Off";
  if (c.provider === "claude-code" || c.provider === "codex") return `${c.label}, signed in on this computer`;
  if (c.provider === "custom") return c.local ? "Custom, on this computer" : "Custom address";
  if (c.provider === "local") return c.local ? "Local model, on this computer" : "Local model, at another address";
  return `${c.label}, with your own key`;
}

// "Your subscriptions": the chips are the services; each runs through its own tool, which does the signing in.
export const SUBSCRIPTIONS: { id: string; chip: string; plan: string; tool: string }[] = [
  { id: "claude-code", chip: "Claude", plan: "Claude subscription (Pro or Max)", tool: "Claude Code" },
  { id: "codex", chip: "ChatGPT", plan: "ChatGPT subscription", tool: "Codex" },
];

export type SubscriptionView = {
  intro: string;
  state: "unknown" | "missing" | "out" | "in";
  who: string; // "Signed in as …", "Signed out", "Claude Code isn't installed", or "" while checking
  action: "" | "install" | "sign-in" | "sign-out";
  actionLabel: string;
  note: string; // under the action
};

// subscriptionView is what the row says for one tool, from its status (null while it is being asked).
// The account is shown only here, on the page.
export function subscriptionView(id: string, st: CLIStatus | null, busy = false): SubscriptionView {
  const sub = SUBSCRIPTIONS.find((x) => x.id === id) ?? SUBSCRIPTIONS[0];
  const intro = `Your ${sub.plan}, through ${sub.tool}. No key needed.`;
  if (!st) return { intro, state: "unknown", who: "Checking…", action: "", actionLabel: "", note: "" };
  if (!st.installed) return { intro, state: "missing", who: `${sub.tool} isn't installed`, action: "install", actionLabel: `Install ${sub.tool}`, note: "" };
  if (!st.signedIn) {
    return {
      intro, state: "out", who: "Signed out", action: "sign-in", actionLabel: busy ? "Waiting for your browser…" : "Sign in",
      note: busy ? "Finish signing in in your browser, or cancel." : "Opens your browser",
    };
  }
  const as = st.account ? `Signed in as ${st.account}` : "Signed in";
  const extra: string[] = [];
  if (st.plan) extra.push(st.plan.charAt(0).toUpperCase() + st.plan.slice(1));
  // A key is not a subscription: say so, so nobody expects their plan to pay.
  const key = /api|console/i.test(st.method ?? "");
  return {
    intro, state: "in", who: extra.length ? `${as} (${extra.join(", ")})` : as, action: "sign-out", actionLabel: "Sign out",
    note: key ? `${sub.tool} is signed in with an API key, not a subscription.` : "",
  };
}

export interface Segment {
  kind: "text" | "draft" | "plugin";
  text: string;
  open?: boolean; // a draft still being written
}

// A fence opens with three or more backticks and the word draft or plugin, and closes with a line of at least as many.
const FENCE = /^(`{3,})(draft|plugin)[^\n]*\n/m;

// segments splits a reply into text, ```draft blocks (Markdown to keep) and ```plugin blocks (a plugin or theme).
export function segments(reply: string): Segment[] {
  const out: Segment[] = [];
  let rest = reply;
  const keep = () => out.filter((s) => s.kind !== "text" || s.text.trim());
  for (;;) {
    const m = FENCE.exec(rest);
    if (!m) break;
    const kind = m[2] as "draft" | "plugin";
    if (m.index > 0) out.push({ kind: "text", text: rest.slice(0, m.index) });
    rest = rest.slice(m.index + m[0].length);
    const end = new RegExp("^`{" + m[1].length + ",}\\s*$", "m").exec(rest);
    if (!end) {
      out.push({ kind, text: rest, open: true });
      return keep();
    }
    out.push({ kind, text: rest.slice(0, end.index).replace(/\n$/, "") });
    rest = rest.slice(end.index + end[0].length);
  }
  if (rest) out.push({ kind: "text", text: rest });
  return keep();
}

export interface DraftFile {
  path: string;
  content: string;
}

const HEADER = /^=== (.+?) ===\s*$/;

// pluginFiles reads the files of a ```plugin block: each starts with a line "=== path ===" and runs to the next one.
// Paths are not judged here; Glossa's own code refuses an unsafe one before anything is written.
export function pluginFiles(body: string): DraftFile[] {
  const files: DraftFile[] = [];
  let cur: { path: string; lines: string[] } | null = null;
  const done = () => {
    if (cur) files.push({ path: cur.path, content: cur.lines.join("\n").replace(/\n+$/, "") + (cur.lines.some((l) => l.trim()) ? "\n" : "") });
  };
  for (const line of body.replace(/\r\n/g, "\n").split("\n")) {
    const h = HEADER.exec(line);
    if (h) {
      done();
      cur = { path: h[1].trim(), lines: [] };
    } else cur?.lines.push(line);
  }
  done();
  return files;
}

// draftFilesText is the files written back as the block's text, for Copy.
export function draftFilesText(files: DraftFile[]): string {
  return files.map((f) => `=== ${f.path} ===\n${f.content.replace(/\n$/, "")}`).join("\n") + "\n";
}

// draftManifest reads the name, kind and description from a draft's plugin.json, when it is there and whole.
export function draftManifest(files: DraftFile[]): { name: string; kind: string; id: string; description: string } | null {
  const f = files.find((x) => x.path === "plugin.json");
  if (!f) return null;
  try {
    const m = JSON.parse(f.content) as Record<string, unknown>;
    const text = (v: unknown) => (typeof v === "string" ? v : "");
    return { name: text(m.name), kind: text(m.kind), id: text(m.id), description: text(m.description) };
  } catch {
    return null;
  }
}

// draftParts is a draft's title (its first heading, or its first words) and its body without
// that heading, for a new note.
export function draftParts(md: string): { title: string; body: string } {
  const lines = md.split("\n");
  const i = lines.findIndex((l) => l.trim());
  if (i >= 0) {
    const h = /^#{1,6}\s+(.*)$/.exec(lines[i].trim());
    if (h) return { title: h[1].trim(), body: lines.slice(i + 1).join("\n").trim() };
  }
  const words = md.replace(/[#>*_`[\]]/g, "").trim().split(/\s+/).slice(0, 8).join(" ");
  return { title: words || "Draft from the assistant", body: md.trim() };
}

export interface FoundRef {
  start: number;
  end: number;
  ref: string; // OSIS
}

// linkRefs turns found references into Markdown links to the passage, leaving ones already
// inside a link, or inside code, as they are.
export function linkRefs(text: string, refs: FoundRef[]): string {
  const skip: [number, number][] = [];
  for (const m of text.matchAll(/\[[^\]\n]*\]\([^)\n]*\)|`[^`\n]*`/g)) skip.push([m.index!, m.index! + m[0].length]);
  let out = "";
  let at = 0;
  for (const r of [...refs].sort((a, b) => a.start - b.start)) {
    if (r.start < at || skip.some(([s, e]) => r.start < e && r.end > s)) continue;
    out += text.slice(at, r.start) + `[${text.slice(r.start, r.end)}](#passage/${encodeURIComponent(r.ref)})`;
    at = r.end;
  }
  return out + text.slice(at);
}

// toolSummary is the short line a tool call shows while it runs.
export function runningLabel(name: string): string {
  const words: Record<string, string> = {
    search_library: "Searching the library", read_passage: "Reading the passage", list_bibles: "Listing your Bibles",
    read_book: "Reading the book", list_notes: "Looking through your notes", read_note: "Reading a note",
    list_sermons: "Looking through your sermons", read_sermon: "Reading a sermon", list_highlights: "Looking through your highlights",
    passage_report: "Gathering a passage report", word_report: "Gathering a word report", look_up_word: "Looking up the word",
    plugin_authoring_guide: "Reading the guide to writing plugins", check_plugin_draft: "Checking the draft",
  };
  return (words[name] ?? "Working") + "â€¦";
}
