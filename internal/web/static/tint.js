// Channel colours (spec 47): a tint the operator gives a strip, kept in
// this browser and keyed by strip id ("in.5"), not by name. The console
// knows nothing of it.

const key = "tints";
const hexRe = /^#[0-9a-f]{6}$/;

function store() {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null; // storage is refused, as in a private window
  }
}

// hslHex turns a hue (degrees), saturation and lightness (0–1) into
// "#rrggbb".
export function hslHex(h, s, l) {
  const k = (n) => (n + h / 30) % 12;
  const a = s * Math.min(l, 1 - l);
  const f = (n) => l - a * Math.max(-1, Math.min(k(n) - 3, 9 - k(n), 1));
  const byte = (x) => Math.round(x * 255).toString(16).padStart(2, "0");
  return "#" + byte(f(0)) + byte(f(8)) + byte(f(4));
}

// The palette: 12 hues across, light to dark down, as rows.
export const HUES = 12;
export const SHADES = [
  [0.55, 0.72],
  [0.6, 0.6],
  [0.55, 0.47],
  [0.5, 0.34],
];
export const PALETTE = SHADES.flatMap(([s, l]) => Array.from({ length: HUES }, (_, i) => hslHex(i * (360 / HUES), s, l)));

// textOn is the scribble text colour that reads on a tint: near-black on
// a light tint, near-white on a dark one.
export function textOn(hex) {
  const lin = (i) => {
    const c = parseInt(hex.slice(i, i + 2), 16) / 255;
    return c <= 0.03928 ? c / 12.92 : ((c + 0.055) / 1.055) ** 2.4;
  };
  const lum = 0.2126 * lin(1) + 0.7152 * lin(3) + 0.0722 * lin(5);
  return lum > 0.18 ? "#0d0f10" : "#f2f4f5";
}

// loadTints reads every tint: { "in.5": "#c9782e" }. Damaged data gives
// {}; an entry that is not a colour is dropped.
export function loadTints(storage = store()) {
  try {
    const v = JSON.parse(storage?.getItem(key) ?? "null");
    if (!v || typeof v !== "object" || Array.isArray(v)) return {};
    const out = {};
    for (const [id, c] of Object.entries(v)) if (typeof c === "string" && hexRe.test(c)) out[id] = c;
    return out;
  } catch {
    return {};
  }
}

// saveTints keeps every tint. A failure to save is not an error: the
// tints then last until the page is closed.
export function saveTints(map, storage = store()) {
  try {
    storage?.setItem(key, JSON.stringify(map));
  } catch {
    // storage is full or refused
  }
}

// setTint returns map with id's tint set, or removed for null.
export function setTint(map, id, color) {
  const out = { ...map };
  if (color && hexRe.test(color)) out[id] = color;
  else delete out[id];
  return out;
}

// The page's tints, shared by every view.
let tints = null;
const listeners = [];

export function tintOf(id) {
  tints ??= loadTints();
  return tints[id] ?? "";
}

// pickTint sets a strip's tint ("" or null for none), saves it, and
// tells every view.
export function pickTint(id, color) {
  tints = setTint(tints ?? loadTints(), id, color);
  saveTints(tints);
  for (const fn of listeners) fn(id);
}

export function onTint(fn) {
  listeners.push(fn);
}
