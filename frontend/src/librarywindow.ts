// The library window (ADR 0026): Glossa started with --window library shows only the Library. It starts no sync,
// updates, local API or plugins, and opening a book there opens it in the main window.

import { bound, onEvent } from "./api";
import { setOpener } from "./document/open";
import { h } from "./dom";
import { prefs } from "./state";
import { openMessage } from "./windowwords";

interface LibraryView {
  el: HTMLElement;
  show(again?: boolean): void | Promise<void>;
  drop?(paths: string[]): void;
  changed?(): void;
}

export function bootLibraryWindow(app: HTMLElement, makeLibrary: () => LibraryView): void {
  const main = h("main", { id: "main", tabindex: "-1" });
  const shell = h("div", { class: "shell lib-window" }, main);
  app.replaceChildren(shell);
  document.title = "Library · Glossa";
  const lib = makeLibrary();
  main.append(lib.el);
  // A book opens in the main window, which comes forward. If that window is gone the library window ends with it.
  setOpener((spec) => {
    void bound()?.OpenInMain?.(openMessage(spec, prefs.reading.mode)).catch((e) => {
      console.warn("could not open in the main window:", e);
    });
  });
  onEvent("files:dropped", (paths) => {
    if (Array.isArray(paths) && paths.length > 0) lib.drop?.(paths as string[]);
  });
  onEvent("library:changed", () => lib.changed?.());
  void lib.show();
  main.focus();
}
