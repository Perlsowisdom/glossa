// onPhone says whether the page is at phone width, where phone.css lays it out and shell/phonebar.ts is the navigation.

export const PHONE = "(max-width: 700px)";

export function onPhone(): boolean {
  return typeof matchMedia === "function" && matchMedia(PHONE).matches;
}
