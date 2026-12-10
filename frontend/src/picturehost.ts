// What the editor needs to keep and show pictures (editor/pictures.ts), over the picture commands (ADR 0021).

import { bound, pick, run } from "./api";
import type { PictureHost } from "./editor/pictures";

const LIMIT = 10 << 20;
const shown = new Map<string, { url: string; width: number; height: number }>(); // id -> its blob URL, for this window

interface Added {
  id: string;
}
interface Got {
  present: boolean;
  mime: string;
  width: number;
  height: number;
  data?: string;
}

function tooLarge(n: number): Error {
  const size = n >= 1 << 20 ? `${(n / (1 << 20)).toFixed(1)} MB` : `${Math.ceil(n / 1024)} KB`;
  return new Error(`This picture is ${size}. Pictures can be up to ${LIMIT >> 20} MB.`);
}

function base64(file: File): Promise<string> {
  return new Promise((ok, no) => {
    const r = new FileReader();
    r.onerror = () => no(new Error("The picture could not be read."));
    r.onload = () => ok(String(r.result).replace(/^data:[^,]*,/, ""));
    r.readAsDataURL(file);
  });
}

export function pictureHost(): PictureHost {
  return {
    async pick() {
      const app = bound();
      const path = app?.PickPicture ? (await app.PickPicture("Choose a picture")) ?? "" : await pick("file", "Choose a picture");
      if (!path) return null;
      return (await run<Added>("picture.add", { path })).id;
    },
    async add(file) {
      if (file.size > LIMIT) throw tooLarge(file.size);
      return (await run<Added>("picture.add", { data: await base64(file) })).id;
    },
    async load(id) {
      const have = shown.get(id);
      if (have) return have;
      const got = await run<Got>("picture.get", { id });
      if (!got.present || !got.data) return null;
      const bin = atob(got.data);
      const bytes = new Uint8Array(bin.length);
      for (let i = 0; i < bin.length; i++) bytes[i] = bin.charCodeAt(i);
      const url = URL.createObjectURL(new Blob([bytes], { type: got.mime }));
      const r = { url, width: got.width, height: got.height };
      shown.set(id, r);
      return r;
    },
  };
}
