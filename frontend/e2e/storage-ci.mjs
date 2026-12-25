// Temporary: runs the Storage check on a GitHub Windows machine, which has no scratch library. Removed after the run.
import assert from "node:assert/strict";
import { build } from "./app.mjs";
import check from "./storage.e2e.mjs";

build();
try {
  await check[0].run({ assert });
  console.log("::notice title=storage::the Storage check passed in the real app");
} catch (e) {
  console.log(`::error title=storage::${String(e.stack ?? e).replace(/\r?\n/g, " | ").slice(0, 1500)}`);
  process.exitCode = 1;
}
