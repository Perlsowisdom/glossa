// What the person chose in the plugin's card, and finding Calibre's content server.

import { Client } from "./api";

export const DEFAULT_ADDRESS = "127.0.0.1:8080";

export type Way = "server" | "folder";
// Which highlights move: "in" (Calibre's into Glossa; the usual), "both" (Glossa's go to Calibre too) or "off".
export type Highlights = "in" | "both" | "off";

export const get = <T>(key: string): Promise<T | null> => glossa.settings.get(key) as Promise<T | null>;
export const put = (key: string, value: unknown): Promise<void> => glossa.settings.set(key, value);

export async function way(): Promise<Way> {
  return (await get<string>("way")) === "folder" ? "folder" : "server";
}

export async function highlightMode(): Promise<Highlights> {
  const v = await get<string>("highlights");
  return v === "both" || v === "off" ? v : "in";
}

// The content server: the address typed in the card, or Calibre's own usual one on this computer, and the user name and password
// when the person saved them (kept as name:password in the system keychain).
export async function server(): Promise<Client> {
  const typed = (await get<string>("address")) || "";
  const creds = (await glossa.secret.get()) || "";
  return new Client("http://" + (typed || DEFAULT_ADDRESS), creds);
}

export async function folderChosen(): Promise<boolean> {
  return (await glossa.folder.info()).chosen;
}
