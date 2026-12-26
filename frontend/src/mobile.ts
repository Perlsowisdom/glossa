// The phone app's side of api.ts (ADR 0008). The native shell puts GlossaAndroid on the page; this turns it into the
// same window.go.main.App and window.runtime the desktop app provides, so no view knows it is on a phone. It does
// nothing anywhere else.

export interface Native {
  // call runs a command ("" lists the commands) and answers later through glossaMobile.done with the same number.
  call(n: number, id: string, params: string): void;
  openURL(url: string): void;
}

export function mobileBridge(native: Native) {
  const waiting = new Map<number, { resolve(v: string): void; reject(e: string): void }>();
  const listeners = new Map<string, ((...d: unknown[]) => void)[]>();
  let next = 0;
  const call = (id: string, params: string) =>
    new Promise<string>((resolve, reject) => {
      waiting.set(++next, { resolve, reject });
      native.call(next, id, params);
    });
  return {
    App: {
      Commands: async () => JSON.parse(await call("", "")),
      Run: call,
      Mode: async () => "",
      OpenReportURL: async (url: string) => native.openURL(url),
    },
    runtime: {
      EventsOn(name: string, fn: (...d: unknown[]) => void) {
        listeners.set(name, [...(listeners.get(name) ?? []), fn]);
      },
      BrowserOpenURL: (url: string) => native.openURL(url),
    },
    // Called by the shell. A failure carries the same text the desktop app's would.
    done(n: number, ok: boolean, text: string) {
      const w = waiting.get(n);
      waiting.delete(n);
      if (ok) w?.resolve(text);
      else w?.reject(text);
    },
    emit(name: string, data: string) {
      for (const fn of listeners.get(name) ?? []) fn(JSON.parse(data));
    },
  };
}

// back handles the phone's Back button inside the page; false means the page has nothing left to close.
function back(): boolean {
  const dialog = [...document.querySelectorAll("dialog[open]")].pop() as HTMLDialogElement | undefined;
  if (dialog) {
    if (dialog.dispatchEvent(new Event("cancel", { cancelable: true }))) dialog.close();
    return true;
  }
  const popover = document.querySelector(".popover");
  if (popover) {
    // Sent from where the focus is, so a popover with steps (books, then chapters) goes back one step.
    const from = popover.contains(document.activeElement) ? document.activeElement! : popover;
    from.dispatchEvent(new KeyboardEvent("keydown", { key: "Escape", bubbles: true, cancelable: true }));
    return true;
  }
  const detail = document.querySelector<HTMLElement>(".library-view:not([hidden]) .lib-detail:not([hidden]) .lib-detail-top button");
  if (detail) {
    detail.click();
    return true;
  }
  const sidebar = document.getElementById("rightbar");
  if (sidebar && !sidebar.hidden) {
    document.querySelector<HTMLElement>(".rrail-toggle")?.click();
    return true;
  }
  // A place's own way back: Settings' list of pages, and the passage a jump in the Reader came from.
  const step = [...document.querySelectorAll<HTMLElement>(".settings-back, .topbar .passage-back:not([hidden])")].find((b) => !b.closest("[hidden]") && (b.matches(".passage-back") || b.checkVisibility()));
  if (step) {
    step.click();
    return true;
  }
  if (location.hash && !/^#reader(\/|$)/.test(location.hash)) {
    location.hash = "#reader";
    return true;
  }
  return false;
}

const w = typeof window === "undefined" ? undefined : (window as unknown as Record<string, unknown>);
if (w?.GlossaAndroid) {
  const bridge = mobileBridge(w.GlossaAndroid as Native);
  w.go = { main: { App: bridge.App } };
  w.runtime = bridge.runtime;
  w.glossaMobile = { done: bridge.done, emit: bridge.emit, back };
  document.documentElement.dataset.phone = "android";
}
