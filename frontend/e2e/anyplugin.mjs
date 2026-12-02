// What the Any checks share: putting the Any plugin in a known state, and running its handlers through the same
// commands the interface uses (plugin.invoke, and plugin.reply for each question it asks). Nothing here reaches
// the real Any app: the plugin is given the fake's address as a typed address, and no usual address.

// answerWith answers a plugin's form: the choices in `by` (a field id, or "<field id>:<row id>", to a value or a
// function of the form), the defaults for the rest. Returns null (closes the form) when `by` says close.
export function answerWith(by = {}) {
  return (spec) => {
    if (by.close === spec.title) return null;
    const out = {};
    for (const f of spec.fields) {
      if (f.type === "mapping") {
        out[f.id] = Object.fromEntries(f.rows.map((r) => [r.id, by[`${f.id}:${r.id}`] ?? r.value ?? ""]));
      } else if (f.type === "select") {
        const pick = typeof by[f.id] === "function" ? by[f.id](f) : by[f.id];
        out[f.id] = pick ?? f.default ?? f.options?.[0]?.value ?? "";
      } else if (f.type === "text") out[f.id] = by[f.id] ?? "";
      else out[f.id] = by[f.id] ?? f.default ?? "";
    }
    return out;
  };
}

// optionLabelled finds the value of the option of a select field whose label is `label`.
export const optionLabelled = (label) => (f) => f.options.find((o) => o.label === label)?.value;

// call runs a handler and answers its forms. It returns what was said (notices), the forms that were asked, and the result.
export async function callPlugin(app, id, handler, arg, answer = answerWith()) {
  const notices = [];
  const forms = [];
  let out = await app.run("plugin.invoke", { id, handler, arg });
  for (;;) {
    notices.push(...out.notices);
    if (out.done) return { notices, forms, result: out.result };
    forms.push(out.dialog.spec);
    const values = answer(out.dialog.spec);
    out = await app.run("plugin.reply", { call: out.call, dialog: out.dialog.id, ...(values ? { values } : {}) });
  }
}

// putAnyInState makes Any a clean plugin: removed (with its links, key and settings) and added back, so it is off with
// nothing in it; then the usual addresses are set to none, and the fake's address is typed. on: true turns it on.
export async function putAnyInState(app, { on = false, address = true } = {}) {
  await app.run("plugin.remove", { id: "any", keep_links: false }).catch(() => {});
  await app.run("plugin.add_back", { id: "any" });
  await app.run("plugin.set_setting", { id: "any", key: "candidates", value: [] });
  if (address) await setAnyAddress(app);
  if (on) await app.run("plugin.enable", { id: "any" });
}

// setAnyAddress points the plugin at the fake Any, then reads the card back to see that Glossa kept it. A check
// that cannot do this fails here, in plain words, instead of later as "couldn't find the Any app".
export async function setAnyAddress(app) {
  const address = app.any.address;
  if (typeof address !== "string" || !address) throw new Error("the fake Any has no address to point the plugin at");
  await app.run("plugin.set_setting", { id: "any", key: "address", value: address });
  const f = ((await app.run("plugin.card", { id: "any" })).fields ?? []).find((x) => x.id === "address");
  if (!f || f.value !== address) throw new Error(`Glossa did not keep the fake Any's address: the card has ${JSON.stringify(f?.value)}, want ${JSON.stringify(address)}`);
}

export const pairAny = (app, space = "Study") =>
  callPlugin(app, "any", "button", { id: "pair" }, answerWith({ space: optionLabelled(space) }));

export const unpairAny = (app) => callPlugin(app, "any", "button", { id: "unpair" });

// The state of the Any plugin's card, as commands report it.
export const anyCard = (app) => app.run("plugin.card", { id: "any" });

export const linksOf = (app) => app.run("plugin.list").then((l) => l.installed.find((p) => p.id === "any")?.links ?? 0);

// The pages of a space in the fake, by title.
export const pagesNamed = (app, name) => app.any.pages().filter((p) => p.name === name);
