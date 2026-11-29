// Themes from plugins (Settings → Appearance). A theme's stylesheet was cleaned by the app to design tokens
// only; here it is put in one <style> element after Glossa's own, so its tokens win. The choice is kept on
// this device.

import { run } from "./api";
import { h } from "./dom";

export interface ThemeInfo { id: string; name: string; css: string }

const KEY = "glossa.plugintheme";
let themes: ThemeInfo[] = [];

function chosen(): string {
  try {
    return localStorage.getItem(KEY) ?? "";
  } catch {
    return "";
  }
}

function apply(): void {
  let el = document.getElementById("plugin-theme") as HTMLStyleElement | null;
  if (!el) {
    el = h("style", { id: "plugin-theme" }) as HTMLStyleElement;
    document.head.append(el);
  }
  el.textContent = themes.find((t) => t.id === chosen())?.css ?? "";
}

// applyInstalledThemes asks which themes are installed and on, and applies the chosen one. A theme that was
// removed or turned off falls back to Glossa's own look.
export async function applyInstalledThemes(): Promise<ThemeInfo[]> {
  try {
    themes = (await run<{ themes: ThemeInfo[] }>("plugin.themes")).themes;
  } catch {
    themes = [];
  }
  apply();
  return themes;
}

export function chosenThemeId(): string {
  return themes.some((t) => t.id === chosen()) ? chosen() : "";
}

export function chooseTheme(id: string): void {
  try {
    if (id) localStorage.setItem(KEY, id);
    else localStorage.removeItem(KEY);
  } catch {
    /* the choice is a convenience */
  }
  apply();
}
