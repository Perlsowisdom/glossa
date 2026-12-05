import { build } from "esbuild";
const r = await build({ entryPoints: ["src/folder.ts"], bundle: true, write: false, format: "esm", platform: "neutral" });
const code = r.outputFiles[0].text + "\nexport {};";
import fs from "node:fs";
fs.writeFileSync("/tmp/folder.mjs", code.replace(/export \{[^}]*\};?/g, "") + "\nglobalThis.readOpf = readOpf;");
