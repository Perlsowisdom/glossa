// Timeline: the Bible's events in order, with the people and places in them (atlas.* commands). The data is downloaded
// only when the person asks for it.

import { Message, run } from "../api";
import { button, clear, h } from "../dom";
import { navigate, setPassage, state } from "../state";
import { AtlasDetail, AtlasEvent, AtlasStatus, AtlasThing, familyText, kilobytes, refLabel } from "../atlaswords";

const PAGE = 60;
const REFS = 24;

// The passage the Reader asked about; the next show() takes it.
let asked = "";
export function showTimelineFor(ref: string) {
  asked = ref;
  navigate("timeline");
}

export function timelineView() {
  const msg = new Message();
  const body = h("div", {});
  const query = h("input", { type: "search", placeholder: "A person, place or event", "aria-label": "Search the timeline" });
  let ref = "";
  let limit = PAGE;
  let turn = 0; // only the newest search is shown

  const el = h("div", { class: "view timeline" }, h("h1", {}, "Timeline"), msg.el, body);

  async function show() {
    if (asked) {
      ref = asked;
      asked = "";
      query.value = "";
      limit = PAGE;
    }
    const st = await msg.attempt(() => run<AtlasStatus>("atlas.status"));
    if (!st) return;
    if (!st.installed) return offer(st);
    await list(st);
  }

  function offer(st: AtlasStatus) {
    const get = button("Download", async () => {
      get.disabled = true;
      get.textContent = "Downloading…";
      const done = await msg.attempt(() => run<AtlasStatus>("atlas.get"));
      get.disabled = false;
      get.textContent = "Download";
      if (done) void show();
    }, { class: "primary" });
    clear(body, h("div", { class: "card" },
      h("p", {}, "See the Bible's events in order, with the people and places in them."),
      h("p", { class: "hint" }, `Downloads about ${kilobytes(st.download_bytes)} from GitHub. Nothing about you or your library is sent.`),
      h("p", { class: "hint" }, st.attribution),
      get));
  }

  async function list(st: AtlasStatus) {
    const mine = ++turn;
    const q = query.value.trim();
    const [events, found] = await Promise.all([
      msg.attempt(() => run<{ events: AtlasEvent[]; total: number }>("atlas.events", { ref, q, limit })),
      q || ref
        ? msg.attempt(() => run<{ things: AtlasThing[] }>("atlas.find", { ref, q, limit: 40 }))
        : Promise.resolve(undefined),
    ]);
    if (!events || mine !== turn) return;
    const things = found?.things ?? [];
    clear(body,
      h("form", { class: "row wrap", onsubmit: (e: Event) => { e.preventDefault(); limit = PAGE; void list(st); } },
        query, h("button", { type: "submit" }, "Search"),
        ref ? button(`In ${ref} ×`, () => { ref = ""; limit = PAGE; void list(st); }, { "aria-label": `Stop showing only ${ref}` })
          : state.parsed ? button(`Only ${state.parsed.display}`, () => { ref = state.parsed!.display; limit = PAGE; void list(st); }) : null),
      things.length ? h("section", { "aria-label": "People and places" }, h("h2", {}, "People and places"),
        h("div", { class: "row wrap" }, things.map(thingButton))) : null,
      h("section", { "aria-label": "Events" }, h("h2", {}, `Events (${events.total})`),
        events.events.length === 0 ? h("p", { class: "empty" }, "No events found.") : h("ol", { class: "timeline-list" }, events.events.map(eventRow)),
        events.total > events.events.length ? button("Show more", () => { limit += PAGE; void list(st); }) : null),
      h("p", { class: "hint" }, st.attribution, " ",
        button("Remove this data", async () => {
          if ((await msg.attempt(() => run("atlas.remove"))) !== undefined) void show();
        }, { class: "link" })));
  }

  function thingButton(t: AtlasThing): HTMLElement {
    return button(t.name, () => void detail(t.id), { class: "link", title: t.about ?? (t.kind === "place" ? "Place" : "Person") });
  }

  function eventRow(e: AtlasEvent): HTMLElement {
    return h("li", {},
      h("span", { class: "timeline-date" }, e.date),
      h("div", {},
        h("strong", {}, e.title), e.ref ? [" ", button(e.ref, () => void open(e.ref!), { class: "link" })] : null,
        h("div", { class: "row wrap" }, e.people.slice(0, 8).map(thingButton), e.places.slice(0, 8).map(thingButton))));
  }

  async function open(to: string) {
    const p = await msg.attempt(() => run<{ display: string; start: number; end: number; osis: string }>("verse.parse", { ref: to }));
    if (!p) return;
    setPassage(p.display, p);
    navigate("reader");
  }

  // detail takes the list's place until Back.
  async function detail(thing: string) {
    const d = await msg.attempt(() => run<AtlasDetail>("atlas.show", { id: thing }));
    if (!d) return;
    turn++;
    const refs = h("div", { class: "row wrap" });
    const fill = (n: number) => clear(refs,
      d.refs.slice(0, n).map((r) => button(refLabel(r), () => void open(r), { class: "link" })),
      d.refs.length > n ? button(`All ${d.refs.length} verses`, () => fill(d.refs.length)) : null);
    fill(REFS);
    const where = d.latitude !== undefined && d.longitude !== undefined
      ? `${d.latitude.toFixed(3)}, ${d.longitude.toFixed(3)}${d.precision ? ` (${d.precision.toLowerCase()})` : ""}` : "";
    clear(body,
      button("← Back to the timeline", () => void show()),
      h("article", { class: "card", "aria-label": d.name },
        h("h2", {}, d.name),
        h("p", { class: "hint" }, [d.type, d.also_called && `also called ${d.also_called.split(",").join(", ")}`,
          d.born && `born ${d.born}`, d.died && `died ${d.died}`, where].filter(Boolean).join(" · ")),
        familyText(d.family).map(([label, who]) => h("p", {}, `${label}: `, who.map((r) => [button(r.name, () => void detail(r.id), { class: "link" }), " "]))),
        d.events.length ? [h("h3", {}, "Events"), h("ol", { class: "timeline-list" }, d.events.map(eventRow))] : null,
        d.refs.length ? [h("h3", {}, "Verses"), refs] : null,
        d.description ? h("details", {}, h("summary", {}, "Description"), h("p", { class: "timeline-about" }, d.description)) : null),
      h("p", { class: "hint" }, d.attribution));
    el.scrollIntoView();
  }

  return { el, show, focus: () => query.focus() };
}
