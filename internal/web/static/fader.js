// The UI's own fader scale, and value formatting. Pure functions.

// OFF stands for minus infinity, as on the server.
export const OFF = -150;
export const MAX_DB = 12;
export const MIN_DB = -90;

// The printed marks, evenly spaced from the top of the travel to the
// bottom. Between marks the scale is linear in dB.
export const MARKS = [12, 6, 0, -5, -10, -20, -40, OFF];

// Below the -40 mark the last stretch runs down to MIN_DB, and the very
// bottom is off.
const points = MARKS.map((db, i) => ({ pos: 1 - i / (MARKS.length - 1), db: db === OFF ? MIN_DB : db }));
const offBelow = 0.012; // positions under this are off

const round1 = (v) => Math.round(v * 10) / 10;

// posToDb converts a position (0 at the bottom, 1 at the top) to dB,
// rounded to a tenth as the console shows it.
export function posToDb(pos) {
  if (!(pos > offBelow)) return OFF;
  if (pos >= 1) return MAX_DB;
  for (let i = 1; i < points.length; i++) {
    const hi = points[i - 1];
    const lo = points[i];
    if (pos >= lo.pos) return round1(lo.db + ((pos - lo.pos) / (hi.pos - lo.pos)) * (hi.db - lo.db));
  }
  return OFF;
}

// dbToPos converts dB to a position.
export function dbToPos(db) {
  if (!(db >= MIN_DB)) return 0;
  if (db >= MAX_DB) return 1;
  for (let i = 1; i < points.length; i++) {
    const hi = points[i - 1];
    const lo = points[i];
    if (db >= lo.db) return lo.pos + ((db - lo.db) / (hi.db - lo.db)) * (hi.pos - lo.pos);
  }
  return 0;
}

// formatDb is the readout text: "+3.0", "0.0", "-8.1", "-∞". With
// approx it is prefixed "≈": the value was measured from the console's
// small on-screen fader and may be off by a pixel's worth.
export function formatDb(db, approx = false) {
  if (db === undefined || db === null) return "";
  if (db <= OFF) return "-∞";
  const text = (db > 0 ? "+" : "") + db.toFixed(1);
  return (approx ? "≈" : "") + (text === "-0.0" ? "0.0" : text);
}

// formatMark labels a scale mark.
export function formatMark(db) {
  return db <= OFF ? "∞" : db > 0 ? "+" + db : String(db);
}

// FINE divides finger movement by this.
export const FINE = 4;

// dragPos is the position after dragging from startPos by pixels (up
// is positive) on a fader with travel pixels of movement.
export function dragPos(startPos, pixels, travel, fine = false) {
  if (!(travel > 0)) return startPos;
  const p = startPos + pixels / travel / (fine ? FINE : 1);
  return p < 0 ? 0 : p > 1 ? 1 : p;
}

// Pan runs from -100 (left) to 100 (right).
export function dragPan(start, pixels, travel, fine = false) {
  if (!(travel > 0)) return start;
  const v = start + ((pixels / travel) * 200) / (fine ? FINE : 1);
  return Math.round(v < -100 ? -100 : v > 100 ? 100 : v);
}

export function formatPan(v) {
  if (v === undefined || v === null) return "";
  if (v === 0) return "C";
  return (v < 0 ? "L" : "R") + Math.abs(v);
}
