// Recorded audio: a small bar over the page that plays a chapter (audio.* commands) and goes on to the next. It
// stays while you move about the app. Recordings stream from the internet, so the bar asks before the first one.

import { Message, run } from "./api";
import { button, clear, h, select } from "./dom";

interface Settings {
  enabled: boolean;
  readers: { id: string; name: string }[];
  attribution: string;
}

interface Chapter {
  ref: string;
  url: string;
}

const READER_KEY = "glossa.audio.reader";

let bar: HTMLElement | null = null;
let player: HTMLAudioElement | null = null;

export function closeAudio() {
  player?.pause();
  player?.removeAttribute("src");
  player = null;
  bar?.remove();
  bar = null;
}

export async function listenTo(ref: string) {
  closeAudio();
  const msg = new Message();
  const body = h("div", { class: "row wrap" });
  const mine = bar = h("div", { class: "audio-bar", role: "region", "aria-label": "Recorded audio" },
    h("div", { class: "audio-main" }, body, msg.el), button("×", closeAudio, { "aria-label": "Close the player" }));
  document.body.append(mine);
  const st = await msg.attempt(() => run<Settings>("audio.settings"));
  if (!st || bar !== mine) return;
  if (st.enabled) return play(st);
  clear(body,
    h("p", { class: "hint" }, "Recordings of the Berean Standard Bible play from audio.bible.helloao.org, which sees your internet address and the chapter. Nothing else is sent."),
    button("Turn on recordings", async () => {
      const on = await msg.attempt(() => run<Settings>("audio.settings", { enable: true }));
      if (on && bar === mine) play(on);
    }, { class: "primary" }));

  function play(s: Settings) {
    const audio = player = h("audio", { controls: true, preload: "none" });
    const title = h("strong", {}, ref);
    const reader = select(s.readers.map((r): [string, string] => [r.id, r.name]), localStorage.getItem(READER_KEY) ?? "souer",
      { "aria-label": "Reader" });
    let at = ref;
    async function load(step: number) {
      const c = await msg.attempt(() => run<Chapter>("audio.chapter", { ref: at, step, reader: reader.value }));
      if (!c || bar !== mine) return;
      // At the end of the Bible there is no next chapter to go on to.
      if (step !== 0 && c.ref === at) return;
      at = c.ref;
      title.textContent = c.ref;
      audio.src = c.url;
      msg.clear();
      // A player that may not start by itself waits for its play button.
      void audio.play().catch(() => {});
    }
    audio.addEventListener("ended", () => void load(1));
    audio.addEventListener("error", () => msg.info("The recording could not be played. Check the internet connection."));
    reader.addEventListener("change", () => {
      localStorage.setItem(READER_KEY, reader.value);
      void load(0);
    });
    clear(body, title,
      button("‹", () => void load(-1), { "aria-label": "Previous chapter" }), audio,
      button("›", () => void load(1), { "aria-label": "Next chapter" }), reader,
      h("p", { class: "hint" }, s.attribution));
    void load(0);
  }
}
