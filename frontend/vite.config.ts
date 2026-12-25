import { defineConfig } from "vite";

// The built files go to dist, which Go embeds (frontend/embed.go). Only dist/.gitkeep is committed
// (src/public puts it back after each build), so build the interface before the desktop app.
export default defineConfig({
  root: "src",
  base: "./",
  build: { outDir: "../dist", emptyOutDir: true, target: "es2020", sourcemap: false },
});
