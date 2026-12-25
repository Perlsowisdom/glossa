// Temporary check of the timeline and recorded audio in the real app; removed after the run.
import { startApp } from "./app.mjs";

const say = (kind, text) => console.log(`::${kind} title=check::${text}`);
const app = await startApp({ fresh: true, net: ["raw.githubusercontent.com"] });
const { page } = app;
let failed = false;
try {
  await page.locator(".rail a.rail-item", { hasText: /^Library$/ }).click();
  await page.locator(".place-tabs a", { hasText: "Timeline" }).filter({ visible: true }).click();
  await page.getByRole("button", { name: "Download", exact: true }).click();
  await page.getByRole("heading", { name: /^Events \(\d+\)/ }).waitFor({ timeout: 90000 });
  say("notice", `timeline: ${await page.getByRole("heading", { name: /^Events/ }).textContent()}`);
  await app.shot("check-1-timeline.png");
  await page.locator(".timeline input[type=search]").fill("Moses");
  await page.locator(".timeline input[type=search]").press("Enter");
  await page.locator(".timeline button.link", { hasText: /^Moses$/ }).first().click();
  await page.getByRole("button", { name: /Back to the timeline/ }).waitFor();
  say("notice", "timeline: searched Moses and opened the person");
  await app.shot("check-2-person.png");

  await page.locator(".rail a.rail-item", { hasText: /^Reader$/ }).click();
  await page.locator(".rail-tools button").first().waitFor();
  say("notice", `rail tools: ${await page.locator(".rail-tools button").evaluateAll((b) => b.map((x) => x.textContent.trim() || x.getAttribute("aria-label")).join(" | "))}`);
  await page.locator(".rail-tools").getByRole("button", { name: /^More/ }).click();
  await page.locator("button", { hasText: "Listen to a recording" }).click();
  await page.getByRole("button", { name: "Turn on recordings" }).click();
  const audio = page.locator(".audio-bar audio");
  await audio.waitFor();
  const playing = (after) => page.waitForFunction((t) => {
    const a = document.querySelector(".audio-bar audio");
    return a && !a.paused && a.currentTime > t;
  }, after, { timeout: 30000 });
  const title = () => page.locator(".audio-bar strong").textContent();
  const state = () => audio.evaluate((a) => `paused=${a.paused} time=${a.currentTime.toFixed(1)} duration=${a.duration} ready=${a.readyState} error=${a.error?.code ?? "none"} src=${a.src}`);
  try {
    await playing(2);
    say("notice", `audio: started by itself, ${await title()}, ${await state()}`);
  } catch {
    say("warning", `audio: did not start by itself, ${await state()}`);
    await audio.evaluate((a) => a.play());
    await playing(2);
    say("notice", `audio: plays once pressed, ${await state()}`);
  }
  await app.shot("check-3-player.png");
  const first = await title();
  await audio.evaluate((a) => { a.currentTime = a.duration - 1; });
  await page.waitForFunction((t) => document.querySelector(".audio-bar strong")?.textContent !== t, first, { timeout: 30000 });
  await playing(1);
  say("notice", `audio: went on from ${first} to ${await title()}`);
  await page.locator(".audio-bar select").selectOption("david");
  await page.waitForFunction(() => document.querySelector(".audio-bar audio").src.includes("david"));
  await playing(1);
  say("notice", `audio: another reader plays, ${await state()}`);
} catch (e) {
  failed = true;
  say("warning", (await page.evaluate(() => [...document.querySelectorAll("button")].filter((b) => b.offsetParent).map((b) => b.textContent.trim() || b.getAttribute("aria-label")).join(" | "))).slice(0, 900));
  say("error", String(e.message ?? e).replace(/\r?\n/g, " ").slice(0, 900));
  await app.shot("check-stopped.png").catch(() => {});
} finally {
  await app.stop();
}
process.exit(failed ? 1 : 0);
