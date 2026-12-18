// The EQ graph's scales and filter curves (spec 45). Pure functions.
//
// The curve is a picture of the EQ, not a measurement of the console:
// it is drawn from the values with the usual textbook filter shapes
// (the analogue prototypes of the audio EQ cookbook). The console's
// own filter shapes are not known.

export const FREQ_MIN = 20;
export const FREQ_MAX = 20000;
export const HPF_MAX = 500; // the high-pass filter stops here on the console
export const GAIN_MAX = 18;
export const Q_MIN = 0.1;
export const Q_MAX = 10;
export const FINE = 4; // FINE divides finger movement by this, as for faders

// The bands, from low to high as they sit on the graph. id is the part
// of the control id after "in.N."; hpf has only "on" and "freq".
export const BANDS = [
  { key: "hpf", id: "hpf", label: "HPF", type: "hpf" },
  { key: "lo", id: "eq.lo", label: "LO", type: "shelf-or-bell", shelf: "loshelf" },
  { key: "lomid", id: "eq.lomid", label: "LO MID", type: "bell" },
  { key: "himid", id: "eq.himid", label: "HI MID", type: "bell" },
  { key: "hi", id: "eq.hi", label: "HI", type: "shelf-or-bell", shelf: "hishelf" },
];

const clamp = (v, lo, hi) => (v < lo ? lo : v > hi ? hi : v);
const span = Math.log(FREQ_MAX / FREQ_MIN);

// freqToX places a frequency on the log axis: 0 at 20 Hz, 1 at 20 kHz.
export function freqToX(f) {
  return Math.log(clamp(f, FREQ_MIN, FREQ_MAX) / FREQ_MIN) / span;
}

export function xToFreq(x) {
  return FREQ_MIN * Math.exp(clamp(x, 0, 1) * span);
}

// gainToY places a gain on the graph: 0 at the top (+18), 1 at the bottom.
export function gainToY(db) {
  return 0.5 - clamp(db, -GAIN_MAX, GAIN_MAX) / (2 * GAIN_MAX);
}

export function yToGain(y) {
  return (0.5 - clamp(y, 0, 1)) * 2 * GAIN_MAX;
}

// The values as the console shows them: whole Hz below 1 kHz and tens
// of Hz above, tenths of a dB, hundredths of Q.
export function roundFreq(f) {
  f = clamp(f, FREQ_MIN, FREQ_MAX);
  return f >= 1000 ? Math.round(f / 10) * 10 : Math.round(f);
}
export const roundGain = (db) => Math.round(clamp(db, -GAIN_MAX, GAIN_MAX) * 10) / 10;
export const roundQ = (q) => Math.round(clamp(q, Q_MIN, Q_MAX) * 100) / 100;

// dragFreq is the frequency after dragging pixels to the right on a
// graph width pixels wide.
export function dragFreq(start, pixels, width, fine = false, max = FREQ_MAX) {
  if (!(width > 0)) return start;
  return roundFreq(Math.min(max, xToFreq(freqToX(start) + pixels / width / (fine ? FINE : 1))));
}

// dragGain is the gain after dragging pixels up on a graph height
// pixels tall.
export function dragGain(start, pixels, height, fine = false) {
  if (!(height > 0)) return start;
  return roundGain(start + ((pixels / height) * 2 * GAIN_MAX) / (fine ? FINE : 1));
}

// Q runs on a log scale: equal travel doubles it anywhere.
const qSpan = Math.log(Q_MAX / Q_MIN);
export const qToPos = (q) => Math.log(clamp(q, Q_MIN, Q_MAX) / Q_MIN) / qSpan;
export const posToQ = (pos) => roundQ(Q_MIN * Math.exp(clamp(pos, 0, 1) * qSpan));
export function dragQ(start, pixels, travel, fine = false) {
  if (!(travel > 0)) return start;
  return posToQ(qToPos(start) + pixels / travel / (fine ? FINE : 1));
}

// dB of (a s² + b s + c) / (d s² + e s + f) at s = j w.
function db(w, a, b, c, d, e, f) {
  const nr = c - a * w * w;
  const ni = b * w;
  const dr = f - d * w * w;
  const di = e * w;
  return 10 * Math.log10((nr * nr + ni * ni) / (dr * dr + di * di));
}

// bandDb is one band's gain in dB at frequency f. band is
// { type: "bell" | "loshelf" | "hishelf" | "hpf", freq, gain, q }.
export function bandDb(band, f) {
  const w = f / band.freq;
  if (band.type === "hpf") return db(w, 1, 0, 0, 1, Math.SQRT2, 1); // 12 dB/octave, -3 dB at freq
  if (!band.gain) return 0;
  const A = Math.pow(10, band.gain / 40);
  const q = clamp(band.q || 1, Q_MIN, Q_MAX);
  switch (band.type) {
    case "loshelf": {
      const k = Math.sqrt(A) / q;
      return db(w, A, A * k, A * A, A, k, 1);
    }
    case "hishelf": {
      const k = Math.sqrt(A) / q;
      return db(w, A * A, A * k, A, 1, k, A);
    }
    default:
      return db(w, 1, A / q, 1, 1, 1 / (A * q), 1);
  }
}

// curveDb is the gain of every band together at frequency f.
export function curveDb(bands, f) {
  let sum = 0;
  for (const b of bands) sum += bandDb(b, f);
  return sum;
}

export function formatFreq(f) {
  if (f === undefined || f === null) return "";
  return f >= 1000 ? (f / 1000).toFixed(2) + " kHz" : Math.round(f) + " Hz";
}

export function formatGain(db) {
  if (db === undefined || db === null) return "";
  const text = (db > 0 ? "+" : "") + db.toFixed(1);
  return (text === "-0.0" ? "0.0" : text) + " dB";
}

export function formatQ(q) {
  return q === undefined || q === null ? "" : "Q " + q.toFixed(2);
}
