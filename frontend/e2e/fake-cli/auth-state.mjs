// Where the fake claude and codex keep whether they are "signed in": a file that exists while they are. The name holds a
// hash of this folder, so two checkouts running the interface tests at once never share it. The tests import this too, to
// sign the fake in or out without going through the app.

import { createHash } from "node:crypto";
import { tmpdir } from "node:os";
import { join } from "node:path";

export const FAKE_ACCOUNT = "fake.person@example.test";

export function authStateFile(tool) {
  const key = createHash("sha1").update(import.meta.dirname.toLowerCase()).digest("hex").slice(0, 10);
  return join(tmpdir(), `glossa-fake-cli-${key}-${tool === "codex" ? "codex" : "claude"}.signedin`);
}
