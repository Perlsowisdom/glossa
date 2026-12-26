// Line icons for the shell, drawn for Glossa on a 24-unit grid. They take the text colour and are
// hidden from screen readers: every icon sits beside a label or inside a named button.

const PATHS: Record<string, string> = {
  search: '<circle cx="10.5" cy="10.5" r="6"/><path d="M15 15l5 5"/>',
  library: '<path d="M4 4h4v16H4zM10 4h4v16h-4z"/><path d="M15.2 5.4l3.6-1 3 15.2-3.6 1z"/>',
  reader: '<path d="M3 5.5C5.5 4.5 9 4.5 12 6.5c3-2 6.5-2 9-1V19c-2.5-1-6-1-9 1-3-2-6.5-2-9-1z"/><path d="M12 6.5V20"/>',
  study: '<path d="M2.5 9.5L12 5l9.5 4.5L12 14z"/><path d="M6.5 11.5V16c1.5 1.6 3.4 2.4 5.5 2.4s4-.8 5.5-2.4v-4.5M21.5 9.5V15"/>',
  work: '<path d="M4 4h10l4 4v12H4z"/><path d="M14 4v4h4"/><path d="M7.5 12.5h7M7.5 16h5"/>',
  grid: '<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M12 4.5v15M12 12h8.5"/>',
  sliders: '<path d="M4 7h9M17 7h3M4 17h3M11 17h9"/><circle cx="15" cy="7" r="2"/><circle cx="9" cy="17" r="2"/>',
  globe: '<circle cx="12" cy="12" r="8.5"/><path d="M3.5 12h17M12 3.5c2.500 2.400 3.700 5.200 3.700 8.500s-1.200 6.100-3.700 8.500c-2.500-2.400-3.700-5.200-3.700-8.500S9.500 5.900 12 3.500z"/>',
  help: '<circle cx="12" cy="12" r="8.5"/><path d="M9.6 9.5a2.5 2.5 0 1 1 3.4 2.3c-.6.3-1 .8-1 1.5v.5"/><path d="M12 16.8v.2"/>',
  panel: '<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M14.5 4.5v15"/>',
  more: '<path d="M6 12h.01M12 12h.01M18 12h.01" stroke-width="3"/>',
  prev: '<path d="M14.5 6l-6 6 6 6"/>',
  next: '<path d="M9.5 6l6 6-6 6"/>',
  close: '<path d="M6 6l12 12M18 6L6 18"/>',
  rail: '<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M9.5 4.5v15"/>',
  up: '<path d="M6 14.5l6-6 6 6"/>',
  down: '<path d="M6 9.5l6 6 6-6"/>',
  plus: '<path d="M12 5v14M5 12h14"/>',
  menu: '<path d="M4 7h16M4 12h16M4 17h16"/>',
  dock: '<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M15 4.5v15"/><path d="M15 4.5h5.5v15H15z" fill="currentColor" stroke="none" opacity=".35"/>',
  dockL: '<rect x="3.5" y="4.5" width="17" height="15" rx="2"/><path d="M9 4.5v15"/><path d="M3.5 4.5H9v15H3.5z" fill="currentColor" stroke="none" opacity=".35"/>',
  swap: '<path d="M4 8h14l-3-3M20 16H6l3 3"/>',
  undock: '<rect x="4.5" y="7.5" width="12" height="12" rx="2"/><path d="M9 3.5h11.5V15M20.5 3.5l-8 8"/>',
  print: '<path d="M7 9V4h10v5"/><rect x="4" y="9" width="16" height="8" rx="2"/><path d="M7 14h10v6H7z"/>',
  check: '<path d="M5 12.5l4.5 4.5L19 7.5"/>',
  pin: '<path d="M9 4h6l-.8 5.2L17 12v1.5H7V12l2.8-2.8z"/><path d="M12 13.5V20"/>',
  clip: '<path d="M18.5 11.5l-6.4 6.4a4 4 0 0 1-5.7-5.7l7-7a2.7 2.7 0 0 1 3.8 3.8l-7 7a1.3 1.3 0 0 1-1.9-1.9l6-6"/>',
  link: '<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/>',
  folder: '<path d="M3.5 7.5V18a1.5 1.5 0 0 0 1.5 1.5h14a1.5 1.5 0 0 0 1.5-1.5V9.5A1.5 1.5 0 0 0 19 8h-7l-2-2.5H5A1.5 1.5 0 0 0 3.5 7z"/>',
  notes: '<rect x="4.5" y="3.5" width="15" height="17" rx="2"/><path d="M8 8h8M8 12h8M8 16h5"/>',
  tag: '<path d="M3.5 12.2V4.5a1 1 0 0 1 1-1h7.7l8.3 8.3a1.4 1.4 0 0 1 0 2l-6.7 6.7a1.4 1.4 0 0 1-2 0z"/><circle cx="8" cy="8" r="1.4"/>',
  bin: '<path d="M4.5 7h15M9.5 7V4.5h5V7"/><path d="M6.5 7l1 12.5h9l1-12.5"/><path d="M10 11v5M14 11v5"/>',
  sermon: '<rect x="9" y="3.5" width="6" height="9" rx="3"/><path d="M6.5 11a5.5 5.5 0 0 0 11 0M12 16.5v4M8.5 20.5h7"/>',
  list: '<path d="M9 6.5h11M9 12h11M9 17.5h11"/><path d="M4.5 6.5h.01M4.5 12h.01M4.5 17.5h.01" stroke-width="2.6"/>',
  plan: '<rect x="3.5" y="5" width="17" height="15" rx="2"/><path d="M3.5 9.5h17M8 3v4M16 3v4"/><path d="M8.5 14.5l2 2 4-4"/>',
  findpage: '<path d="M19 9.5V8l-5-5H6.5A1.5 1.5 0 0 0 5 4.5v15A1.5 1.5 0 0 0 6.5 21H10"/><circle cx="15" cy="15" r="3.6"/><path d="M17.7 17.7l3 3"/>',
  report: '<path d="M5 20.5V10M10 20.5V4M15 20.5v-7M20 20.5H3"/>',
  filter: '<path d="M4 5.5h16l-6 7.5v5.5l-4 1.5v-7z"/>',
  covers: '<rect x="4" y="4" width="6.5" height="7" rx="1"/><rect x="13.5" y="4" width="6.5" height="7" rx="1"/><rect x="4" y="13.5" width="6.5" height="7" rx="1"/><rect x="13.5" y="13.5" width="6.5" height="7" rx="1"/>',
  rows: '<path d="M4 6h16M4 12h16M4 18h16"/>',
  bullets: '<path d="M10 6.5h10M10 12h10M10 17.5h10"/><circle cx="5" cy="6.5" r="1.3" fill="currentColor" stroke="none"/><circle cx="5" cy="12" r="1.3" fill="currentColor" stroke="none"/><circle cx="5" cy="17.5" r="1.3" fill="currentColor" stroke="none"/>',
  numbers: '<path d="M10 6.5h10M10 12h10M10 17.5h10"/><path d="M4 4.8l1.4-.8v5M3.6 10.4c.3-.6 1-1 1.7-.8.9.3 1 1.2.4 1.9L3.6 14h2.6M3.7 16.2c.4-.4 1-.6 1.6-.4.8.3.8 1.3 0 1.6.9.2 1 1.4.1 1.7-.6.2-1.3 0-1.7-.4" stroke-width="1.3"/>',
  quote: '<path d="M5 17.5c0-4 1-7.5 4.5-9.5M5 17.5h4v-4H5zM14 17.5c0-4 1-7.5 4.5-9.5M14 17.5h4v-4h-4z"/>',
  chevron: '<path d="M7 10l5 5 5-5"/>',
  calendar: '<rect x="3.5" y="5" width="17" height="15" rx="2"/><path d="M3.5 9.5h17M8 3v4M16 3v4"/>',
  copy: '<rect x="8.5" y="8.5" width="11" height="11" rx="2"/><path d="M15.5 8.5V6a1.5 1.5 0 0 0-1.5-1.5H6A1.5 1.5 0 0 0 4.5 6v8A1.5 1.5 0 0 0 6 15.5h2.5"/>',
  image: '<rect x="3.5" y="4.5" width="17" height="15" rx="1.5"/><circle cx="9" cy="10" r="1.6"/><path d="M4 17.5l5-4.5 3.5 3 3-2.5 4.5 4"/>',
  pen: '<path d="M4 20l1-4.5L15.5 5a2 2 0 0 1 3 3L8 18.5z"/><path d="M13.5 7l3 3"/>',
  // A closed book with a plus on its cover: the editor's Insert control.
  checklist: '<rect x="3.5" y="4.5" width="5" height="5" rx="1"/><path d="M4.8 7l1 1 1.6-1.8" stroke-width="1.4"/><rect x="3.5" y="14.5" width="5" height="5" rx="1"/><path d="M11.5 7h9M11.5 17h9"/>',
  divider: '<path d="M3.5 12h17"/><path d="M7 7h10M7 17h10" opacity=".45"/>',
  table: '<rect x="3.5" y="4.5" width="17" height="15" rx="1.5"/><path d="M3.5 9.5h17M3.5 14.5h17M9.5 9.5v10M15 9.5v10"/>',
  code: '<path d="M8.5 7.5L4 12l4.5 4.5M15.5 7.5L20 12l-4.5 4.5"/>',
  "book-plus": '<path d="M5 4.5A1.5 1.5 0 0 1 6.5 3H19v15H6.5A1.5 1.5 0 0 0 5 19.5z"/><path d="M5 19.5A1.5 1.5 0 0 0 6.5 21H19v-3"/><path d="M12 7.5v6M9 10.5h6"/>',
  highlight: '<path d="M14.5 4.5l5 5-8.5 8.5H6v-5z"/><path d="M4 20.5h16"/>',
  eraser: '<path d="M8 19.5H20"/><path d="M14.8 4.8l4.4 4.4-8.6 8.7H7.2L4.6 15.3z"/><path d="M9 10.5l4.5 4.5"/>',
  undo: '<path d="M9 7L4.5 11.5 9 16"/><path d="M5 11.5h9a5 5 0 0 1 0 10h-3" transform="translate(0 -5)"/>',
  redo: '<path d="M15 7l4.5 4.5L15 16"/><path d="M19 11.5h-9a5 5 0 0 0 0 10h3" transform="translate(0 -5)"/>',
  contents: '<path d="M4 6h16M4 12h16M4 18h10"/>',
  drag: '<path d="M9 6h.01M15 6h.01M9 12h.01M15 12h.01M9 18h.01M15 18h.01" stroke-width="2.6"/>',
  sync: '<path d="M19.5 12a7.5 7.5 0 0 0-13-5.1L4.5 9"/><path d="M4.5 4.5V9H9"/><path d="M4.5 12a7.5 7.5 0 0 0 13 5.1l2-2.1"/><path d="M19.5 19.5V15H15"/>',
  download: '<path d="M12 4v11M7 10.5l5 5 5-5"/><path d="M5 19.5h14"/>',
  play: '<path d="M8 5.5v13l10.5-6.5z" fill="currentColor"/>',
  pause: '<path d="M8.5 5.5v13M15.5 5.5v13" stroke-width="3"/>',
  stop: '<rect x="6.5" y="6.5" width="11" height="11" rx="1.5" fill="currentColor"/>',
  skipprev: '<path d="M6.5 6v12" /><path d="M18 6v12l-8.5-6z" fill="currentColor"/>',
  skipnext: '<path d="M17.5 6v12" /><path d="M6 6v12l8.5-6z" fill="currentColor"/>',
  speaker: '<path d="M4.5 9.5h3.5l5-4v13l-5-4H4.5z"/><path d="M16 9a4 4 0 0 1 0 6M18.5 6.5a7.5 7.5 0 0 1 0 11"/>',
  interlinear: '<path d="M4.5 5.5h6M13.5 5.5h6" stroke-width="2.2"/><path d="M4.5 9.5h6M13.5 9.5h6" opacity=".6"/><path d="M4.5 14.5h6M13.5 14.5h6" stroke-width="2.2"/><path d="M4.5 18.5h6M13.5 18.5h6" opacity=".6"/>',
  unlink:'<path d="M10 14a4 4 0 0 0 5.7 0l3-3a4 4 0 0 0-5.7-5.7l-1 1"/><path d="M14 10a4 4 0 0 0-5.7 0l-3 3a4 4 0 0 0 5.7 5.7l1-1"/><path d="M4 4l16 16"/>',
};

// The logo, a pen nib with a cross (build/icon/glossa-mark.svg with its margins cut off), in the colour of its text.
export function nibMark(): SVGSVGElement {
  const svg = document.createElementNS("http://www.w3.org/2000/svg", "svg");
  svg.setAttribute("viewBox", "36 12 56 103");
  svg.setAttribute("class", "nib-mark");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  svg.innerHTML = '<path fill="currentColor" d="M46 14H82V27H46Z M46 31H82V34C96.68 54.55 92.2 67.45 65.75 112.99V82H68.5V61H79V52H68.5V41H59.5V52H49V61H59.5V82H62.25V112.99C35.8 67.45 31.32 54.55 46 34Z"/>';
  return svg;
}

export function icon(name: keyof typeof PATHS | string): SVGSVGElement {
  const NS = "http://www.w3.org/2000/svg";
  const svg = document.createElementNS(NS, "svg");
  svg.setAttribute("viewBox", "0 0 24 24");
  svg.setAttribute("class", "icon");
  svg.setAttribute("aria-hidden", "true");
  svg.setAttribute("focusable", "false");
  svg.innerHTML = PATHS[name] ?? "";
  return svg;
}
