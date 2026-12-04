// Settings → Connections: links to other programs and services, such as Zotero, are plugins now. Each is
// turned on and set up in Settings → Plugins, where its card also says what it sends. This page only says so.

import { h } from "../dom";

export function connectionsSection(): HTMLElement {
  return h("div", { class: "connections-plugins" },
    h("p", {}, "Links to other programs and services, such as Zotero, are plugins now. Each one is off until you turn it on, and is set up in ",
      h("a", { href: "#settings/plugins" }, "Settings → Plugins"), ", where its card says exactly what it sends."));
}
