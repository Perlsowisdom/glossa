// SPDX-License-Identifier: Apache-2.0
// A connection: a settings card with an address and a token, a menu entry that sends a note, and a link that
// remembers where it went, so the next send updates it instead of making a second copy.
// The service it expects: GET /pages, POST /pages and PUT /pages/<id>, with "Authorization: Bearer <token>".

// A message for the person, shown as it is, without "ran into a problem".
function plain(message) {
  const error = new Error(message);
  error.plain = true;
  return error;
}

async function call(method, path, body) {
  const address = await glossa.settings.get("address");
  const token = await glossa.secret.get();
  const reply = await glossa.net.fetch("http://" + address + path, {
    method,
    headers: { Authorization: "Bearer " + token, "Content-Type": "application/json" },
    body: body && JSON.stringify(body),
    waitOnLimit: true,
  });
  if (reply.status === 401) throw plain("The service did not accept the token");
  return reply;
}

glossa.register({
  async ready() {
    return !!(await glossa.settings.get("address")) && !!(await glossa.secret.get());
  },

  async button() {
    const reply = await call("GET", "/pages");
    if (!reply.ok) throw plain("The service answered " + reply.status);
    glossa.ui.notice("The service answered");
  },

  async menu({ itemId }) {
    const note = await glossa.items.get("note", itemId);
    const page = { title: note.title, text: note.body };
    const link = await glossa.links.get("note", itemId);
    let outsideId = link && link.outsideId;
    let reply = outsideId ? await call("PUT", "/pages/" + encodeURIComponent(outsideId), page) : null;
    if (!reply || reply.status === 404) {
      reply = await call("POST", "/pages", page);
      if (reply.ok) outsideId = String(JSON.parse(reply.body).id);
    }
    if (!reply.ok) throw plain("The service answered " + reply.status);
    await glossa.links.set("note", itemId, { outsideId });
    glossa.ui.notice("Sent " + (note.title || "your note"));
  },

  async status() {
    const address = await glossa.settings.get("address");
    if (!address) return [{ text: "Type the address of the service.", tone: "warn" }];
    if (!(await glossa.secret.get())) return [{ text: "Save the token.", tone: "warn" }];
    return [{ text: "Sends to " + address, tone: "ok" }];
  },
});
