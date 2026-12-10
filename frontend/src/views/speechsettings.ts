// Settings → Appearance → Reading: Read aloud. The voice (the computer's own voices, grouped by language), the speed,
// and a Test voice button. Kept on this device (readaloud.ts speechPrefs). Nothing is downloaded or sent.

import { segmented, settingRow } from "../controls";
import { button, clear, h, id } from "../dom";
import { setSpeechPrefs, speechPrefs, systemVoices, testVoice, voicesReady } from "../readaloud";
import { NO_ENGINE, RATES, groupVoices } from "../speechwords";

const AUTO = "Automatic: a voice in the book's language";

function languageName(code: string): string {
  try {
    return new Intl.DisplayNames([navigator.language || "en"], { type: "language" }).of(code) ?? code;
  } catch {
    return code;
  }
}

export function speechSettings(): HTMLElement {
  const sid = id("voice");
  const select = h("select", { id: sid, class: "voice-select", "data-setting": "voice" });
  const note = h("p", { class: "hint", role: "status", "data-speech-status": "" });
  const voiceRow = settingRow("Voice", "The voices your computer already has; none are downloaded and nothing is sent anywhere. Kept on this device.", select, sid);
  const rate = segmented({ label: "Speed", small: true, value: String(speechPrefs.rate), options: RATES.map(([v, l]) => [String(v), l] as [string, string]),
    onChange: (v) => setSpeechPrefs({ rate: Number(v) }) });
  const rateRow = settingRow("Speed", undefined, rate);
  const test = button("Test voice", async () => {
    note.textContent = "";
    if (!(await testVoice())) note.textContent = NO_ENGINE;
  }, { "data-speech-test": "" });
  const testRow = settingRow("Try it", "Reads a short sentence in the voice and speed chosen.", h("div", { class: "speech-test" }, test));
  const el = h("div", { class: "speech-settings", "data-speech": "" }, h("h4", {}, "Read aloud"), voiceRow, rateRow, testRow, note);

  function fill() {
    const voices = systemVoices();
    if (!voices.length) {
      clear(select, h("option", { value: "" }, "No voices found"));
      select.disabled = true;
      test.disabled = true;
      note.textContent = NO_ENGINE;
      return;
    }
    select.disabled = false;
    test.disabled = false;
    note.textContent = "";
    const groups = groupVoices(voices, navigator.language || "", languageName);
    clear(select, h("option", { value: "" }, AUTO),
      groups.map((g) => h("optgroup", { label: g.label },
        g.voices.map((v) => h("option", { value: v.voiceURI, selected: v.voiceURI === speechPrefs.voice }, `${v.name} (${v.lang})`)))));
    select.value = voices.some((v) => v.voiceURI === speechPrefs.voice) ? speechPrefs.voice : "";
  }
  select.addEventListener("change", () => setSpeechPrefs({ voice: select.value }));
  void voicesReady().then(fill);
  const synth = (window as unknown as { speechSynthesis?: EventTarget }).speechSynthesis;
  const changed = () => {
    if (!el.isConnected) synth?.removeEventListener?.("voiceschanged", changed); // this page was drawn again
    else fill();
  };
  synth?.addEventListener?.("voiceschanged", changed);
  return el;
}
