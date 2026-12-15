// A fake `claude` or `codex` for the interface tests: prints canned JSON lines and never touches
// the network or any real tool. claude.cmd and codex.cmd run it as `node fake-cli.mjs <tool> <args>`.
//
//   --version               prints a version
//   auth status --json     Claude Code's sign-in commands (T96); Codex's are login status, login and logout.
//   auth login --claudeai  The state is a file that exists while signed in (auth-state.mjs). They answer at once
//   auth logout            and never read standard input. The account is the fake one named in auth-state.mjs.
//   a question that has    prints a tool call and an answer that mentions Romans 8:28
//     "Romans 8"
//   a question that has    writes the process IDs of itself and a child to glossa-fake-cli.pids
//     "stop test"            in the temp folder, streams a first word, then waits for a minute
//
// The prompt is read from standard input, as the app sends it.

import { spawn } from "node:child_process";
import { appendFileSync } from "node:fs";
import { tmpdir } from "node:os";
import { join } from "node:path";
import { existsSync, rmSync, writeFileSync } from "node:fs";
import { FAKE_ACCOUNT, authStateFile } from "./auth-state.mjs";

const [tool, ...args] = process.argv.slice(2);
if (args.includes("--version")) {
  console.log(tool === "codex" ? "codex-cli 0.99.0" : "2.1.0 (Claude Code)");
  process.exit(0);
}

// The sign-in commands answer at once and never wait for input.
const cmdLine = args.join(" ");
const signedIn = () => existsSync(authStateFile(tool));
if (tool === "codex" ? ["login status", "login", "logout"].includes(cmdLine) : ["auth status --json", "auth login --claudeai", "auth logout"].includes(cmdLine)) {
  if (cmdLine === "auth status --json") {
    if (signedIn()) console.log(JSON.stringify({ loggedIn: true, authMethod: "claude.ai", apiProvider: "firstParty", email: FAKE_ACCOUNT, subscriptionType: "max" }));
    else { console.log(JSON.stringify({ loggedIn: false, authMethod: "none", apiProvider: "firstParty" })); process.exit(1); }
  } else if (cmdLine === "login status") {
    if (signedIn()) console.error("Logged in using ChatGPT");
    else { console.error("Not logged in"); process.exit(1); }
  } else if (cmdLine === "auth logout" || cmdLine === "logout") {
    rmSync(authStateFile(tool), { force: true });
    console.log("Signed out.");
  } else {
    // A login that finishes after a moment, as if the person had finished in the browser.
    await new Promise((r) => setTimeout(r, 400));
    writeFileSync(authStateFile(tool), "1");
    console.log("Signed in.");
  }
  process.exit(0);
}

let prompt = "";
for await (const c of process.stdin) prompt += c;
// The question is the part after the app's instructions.
const q = prompt.split("The person's new question:").at(-1);
const out = (v) => console.log(JSON.stringify(v));
const pause = (ms) => new Promise((r) => setTimeout(r, ms));
const claude = tool !== "codex";
const text = (t) => (claude
  ? out({ type: "stream_event", event: { type: "content_block_delta", delta: { type: "text_delta", text: t } } })
  : out({ type: "item.completed", item: { id: `m${Math.random()}`, type: "agent_message", text: t } }));

if (q.includes("stop test")) {
  const pids = join(tmpdir(), "glossa-fake-cli.pids");
  // A child that would outlive its parent if only the parent were killed.
  const child = spawn(process.execPath, ["-e", "setTimeout(() => {}, 120000)"], { stdio: "ignore" });
  appendFileSync(pids, `${process.pid}\n${child.pid}\n`);
  text("Thinking about it. ");
  await pause(120000);
  process.exit(0);
}

if (q.includes("Romans 8")) {
  const input = { ref: "Romans 8", bible: "KJV" };
  const result = "For to be carnally minded is death; but to be spiritually minded is life and peace.";
  if (claude) {
    out({ type: "system", subtype: "init", session_id: "fake-session" });
    text("Let me read it. ");
    await pause(150);
    out({ type: "assistant", message: { content: [{ type: "text", text: "Let me read it. " }, { type: "tool_use", id: "toolu_1", name: "mcp__glossa__read_passage", input }] } });
    await pause(150);
    out({ type: "user", message: { content: [{ type: "tool_result", tool_use_id: "toolu_1", content: [{ type: "text", text: result }] }] } });
  } else {
    out({ type: "thread.started", thread_id: "fake-thread" });
    out({ type: "item.started", item: { id: "item_1", type: "mcp_tool_call", server: "glossa", tool: "read_passage", arguments: input, status: "in_progress" } });
    await pause(150);
    out({ type: "item.completed", item: { id: "item_1", type: "mcp_tool_call", server: "glossa", tool: "read_passage", arguments: input, result: { content: [{ type: "text", text: result }] }, status: "completed" } });
  }
  for (const t of ["Paul says in ", "Romans 8:28 ", "that God works all things ", "together for good."]) {
    text(t);
    await pause(80);
  }
} else {
  text("OK.");
}
if (claude) out({ type: "result", subtype: "success", is_error: false, result: "done" });
else out({ type: "turn.completed", usage: {} });
