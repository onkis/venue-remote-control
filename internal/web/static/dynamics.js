// The COMP and GATE sections of the CHANNEL view (specs 49 and 50): the
// selected channel's built-in Compressor/Limiter or Expander/Gate, as a
// transfer-curve graph with live gain-reduction and level meters,
// faders, sliders and the side-chain. The layout follows the dMix-128
// compressor screen Mike gave as a reference (30 Dec 2026).

import { Panel, clamp, dragByPos, el, button } from "./widgets.js";
import { meterDb } from "./meters.js";

// Ranges and defaults are the Profile Guide's (chapter 16), as in
// internal/mixer/dyn.go.
export const RANGES = {
  comp: {
    threshold: [-40, 20, 0], ratio: [1.25, 100, 2], attack: [0.1, 200, 10], release: [10, 4000, 100],
    knee: [0, 100, 0], gain: [-40, 20, 0],
  },
  gate: {
    threshold: [-60, 20, 0], ratio: [1.25, 100, 100], attack: [0.02, 500, 1], release: [10, 4000, 250],
    hold: [10, 4000, 100], range: [-80, 0, -20],
  },
};
export const FILTER = [10, 20000]; // side-chain HPF and LPF, Hz
export const GRAPH = [-80, 20]; // the graph's dB span, both axes

// sig3 rounds to three significant figures, as the console shows times,
// ratios and frequencies.
export function sig3(v) {
  if (v === 0) return 0;
  const p = 10 ** (2 - Math.floor(Math.log10(Math.abs(v))));
  return Math.round(v * p) / p;
}

// Log scales for times, ratios and frequencies; linear for dB and knee.
export const logToPos = (v, lo, hi) => clamp(Math.log(v / lo) / Math.log(hi / lo), 0, 1);
export const posToLog = (pos, lo, hi) => clamp(sig3(lo * (hi / lo) ** clamp(pos, 0, 1)), lo, hi);
export const linToPos = (v, lo, hi) => clamp((v - lo) / (hi - lo), 0, 1);
export const posToLin = (pos, lo, hi, step = 0.1) => clamp(Math.round((lo + clamp(pos, 0, 1) * (hi - lo)) / step) * step, lo, hi);

// step rounds a time to what the console takes when it is typed:
// attack to whole microseconds, release and hold to whole milliseconds,
// then to three figures (as internal/mixer/dyn.go dynStep).
export function step(param, v) {
  if (param === "attack") return sig3(Math.round(v * 1000)) / 1000;
  if (param === "release" || param === "hold") return sig3(Math.round(v));
  return v;
}

const fix0 = (text) => (text === "-0.0" ? "0.0" : text);
export function formatDb(v) {
  if (typeof v !== "number") return "";
  return fix0((v > 0 ? "+" : "") + v.toFixed(1)) + " dB";
}
// formatMs shows a time as the console does, to three figures:
// "41.0 µs", "5.00 ms", "500 ms", "4.00 s".
export function formatMs(ms) {
  if (typeof ms !== "number") return "";
  if (ms < 1) return (ms * 1000).toPrecision(3) + " µs";
  if (ms >= 1000) return (ms / 1000).toPrecision(3) + " s";
  return ms.toPrecision(3) + " ms";
}
export function formatRatio(r) {
  if (typeof r !== "number") return "";
  if (r >= 100) return "100:1";
  return (r >= 10 ? r.toFixed(1) : r.toFixed(2)) + ":1";
}
export function formatHz(f) {
  if (typeof f !== "number") return "";
  return f < 1000 ? Math.round(f) + " Hz" : (f / 1000).toPrecision(3) + " kHz";
}

// compGR is a static compressor's gain reduction in dB for a signal at
// level dB, softened over a knee knee/5 dB wide. It is a picture of the
// console's compressor, not a measurement (the Go demo uses the same).
export function compGR(level, threshold, ratio, knee) {
  const w = knee / 5;
  const over = level - threshold;
  if (2 * over <= -w) return 0;
  if (w > 0 && 2 * Math.abs(over) < w) {
    const x = over + w / 2;
    return ((1 - 1 / ratio) * x * x) / (2 * w);
  }
  return over * (1 - 1 / ratio);
}

// gateGR is an expander/gate's gain reduction in dB, at most -range.
export function gateGR(level, threshold, ratio, range) {
  const under = threshold - level;
  if (under <= 0) return 0;
  return Math.min(-range, under * (ratio - 1));
}

// curve is the processor's output level for an input level, in dB.
export function curve(proc, p, level) {
  if (proc === "comp") return level - compGR(level, p.threshold, p.ratio, p.knee) + p.gain;
  return level - gateGR(level, p.threshold, p.ratio, p.range);
}

// mode names what the ratio makes the processor.
export function mode(proc, ratio) {
  if (proc === "comp") return ratio >= 100 ? "LIMIT" : "COMP";
  return ratio >= 100 ? "GATE" : "EXP";
}

// The parts of each processor's screen.
const LAYOUT = {
  comp: { title: "COMP", faders: ["threshold", "ratio", "gain"], sliders: ["attack", "release", "knee"], grMax: 30 },
  gate: { title: "GATE", faders: ["threshold", "ratio", "range"], sliders: ["attack", "hold", "release"], grMax: 80 },
};
const LABELS = { threshold: "THRESH", ratio: "RATIO", gain: "GAIN", range: "RANGE", attack: "ATTACK", release: "RELEASE", knee: "KNEE", hold: "HOLD" };

// scale is how a parameter moves on its slider and shows.
function scale(proc, param) {
  const [lo, hi, def] = RANGES[proc][param];
  switch (param) {
    case "threshold":
    case "gain":
    case "range":
      return { toPos: (v) => linToPos(v, lo, hi), fromPos: (p) => posToLin(p, lo, hi), format: formatDb, reset: def };
    case "knee":
      return { toPos: (v) => linToPos(v, lo, hi), fromPos: (p) => posToLin(p, lo, hi, 1), format: (v) => (typeof v === "number" ? String(Math.round(v)) : ""), reset: def };
    case "ratio":
      return { toPos: (v) => logToPos(v, lo, hi), fromPos: (p) => posToLog(p, lo, hi), format: formatRatio, reset: def };
  }
  return { toPos: (v) => logToPos(v, lo, hi), fromPos: (p) => clamp(step(param, posToLog(p, lo, hi)), lo, hi), format: formatMs, reset: def };
}

export class DynPanel extends Panel {
  // proc is "comp" or "gate"; levels is the meter feed (meters.js).
  constructor(root, store, levels, { id, channel, fine, proc }) {
    super(store, { id, channel, fine });
    this.root = root;
    this.levels = levels;
    this.proc = proc;
    const lay = LAYOUT[proc];
    const pid = (part) => this.id(proc + "." + part);
    this.gr = 0; // the gain reduction drawn, eased
    this.lastTick = 0;

    // Header: IN, the mode, and the side-chain's key switches.
    const head = el("div", "dyn-head");
    this.inBtn = this.toggle(button("dyn-in", "IN", `Switch the ${proc === "comp" ? "compressor" : "gate"} in or out`), () => pid("on"));
    this.modeTag = el("span", "dyn-mode", lay.title);
    const sc = el("span", "dyn-sc-label", "SIDE-CHAIN");
    this.keyIn = this.toggle(button("dyn-key", "KEY IN", "Put the side-chain key in circuit"), () => pid("key.on"));
    head.append(this.inBtn, this.modeTag, sc);
    if (proc === "gate") {
      this.source = el("output", "dyn-source");
      this.source.title = "The gate's key source, chosen on the console";
      head.append(this.source);
    }
    head.append(this.keyIn);
    // The console shows one processor's side-chain at a time (its C/L
    // and E/G tabs), and only the one in front is read. Until this one
    // has been, a button brings its tab to the front.
    this.keyTab = button("dyn-key-tab", proc === "comp" ? "SHOW C/L SIDE-CHAIN" : "SHOW E/G SIDE-CHAIN", "Bring this side-chain's tab to the front on the console, so it can be read");
    this.keyTab.onclick = () => {
      const ch = this.channel();
      if (ch) store.tap(ch + ".key.tab", proc);
    };
    head.append(this.keyTab);

    // Body: the graph, the meters beside it, the faders.
    const body = el("div", "dyn-body");
    this.graph = el("div", "dyn-graph");
    this.canvas = el("canvas");
    this.canvas.setAttribute("role", "img");
    this.canvas.setAttribute("aria-label", proc === "comp" ? "Compressor curve" : "Gate curve");
    this.graph.append(this.canvas);
    this.meterCanvas = el("canvas", "dyn-meters");
    this.meterCanvas.setAttribute("aria-label", "Level and gain reduction");
    const faders = el("div", "dyn-faders");
    for (const p of lay.faders) faders.append(this.slider(LABELS[p], () => pid(p), { ...scale(proc, p), vertical: true }));
    body.append(this.graph, this.meterCanvas, faders);

    // Under it: the time sliders, then the side-chain filters.
    const sliders = el("div", "dyn-sliders");
    for (const p of lay.sliders) sliders.append(this.slider(LABELS[p], () => pid(p), scale(proc, p)));
    const filters = el("div", "dyn-filters");
    this.hpfIn = this.toggle(button("dyn-filter-in", "HPF", "Side-chain high-pass filter in or out"), () => pid("key.hpf.on"));
    this.lpfIn = this.toggle(button("dyn-filter-in", "LPF", "Side-chain low-pass filter in or out"), () => pid("key.lpf.on"));
    this.scTrack = el("div", "dyn-sc-track");
    this.scTrack.setAttribute("role", "group");
    this.scTrack.setAttribute("aria-label", "Side-chain filter frequencies");
    this.hpfThumb = el("div", "dyn-sc-thumb hpf");
    this.lpfThumb = el("div", "dyn-sc-thumb lpf");
    this.scTrack.append(el("div", "dyn-sc-band"), this.hpfThumb, this.lpfThumb);
    this.hpfOut = el("output", "dyn-sc-value");
    this.lpfOut = el("output", "dyn-sc-value");
    filters.append(el("span", "in-label", "SC FILTERS"), this.hpfIn, this.hpfOut, this.scTrack, this.lpfOut, this.lpfIn);

    this.unread = el("p", "in-unread", "");
    root.append(this.unread, head, body, sliders, filters);
    this.wireGraph(pid);
    this.wireFilters(pid);
    this.ctx = this.canvas.getContext("2d");
    this.mctx = this.meterCanvas.getContext("2d");
  }

  // params reads the processor's numbers from the store (defaults where
  // the console has not shown them).
  params() {
    const out = {};
    for (const [k, r] of Object.entries(RANGES[this.proc])) {
      const v = this.store.value(this.id(this.proc + "." + k));
      out[k] = typeof v === "number" ? v : r[2];
    }
    return out;
  }

  // wireGraph lets the threshold handle be dragged left and right.
  wireGraph(pid) {
    const store = this.store;
    let d = null;
    this.canvas.style.touchAction = "none";
    this.canvas.addEventListener("pointerdown", (e) => {
      if (e.button > 0 || d) return;
      const id = pid("threshold");
      if (!id || !store.grab(id)) return;
      e.preventDefault();
      this.canvas.setPointerCapture(e.pointerId);
      d = { id, pointer: e.pointerId, x: e.clientX, start: store.value(id), travel: this.canvas.clientWidth };
    });
    const [lo, hi] = RANGES[this.proc].threshold;
    this.canvas.addEventListener("pointermove", (e) => {
      if (!d || e.pointerId !== d.pointer) return;
      // The graph spans GRAPH dB, so the handle follows the finger.
      const span = GRAPH[1] - GRAPH[0];
      const toPos = (v) => (v - GRAPH[0]) / span;
      const fromPos = (p) => clamp(Math.round((GRAPH[0] + p * span) * 10) / 10, lo, hi);
      store.move(d.id, dragByPos(d.start, e.clientX - d.x, d.travel, toPos, fromPos, this.fine()));
    });
    const end = (e) => {
      if (!d || e.pointerId !== d.pointer) return;
      store.release(d.id);
      d = null;
    };
    for (const ev of ["pointerup", "pointercancel", "lostpointercapture"]) this.canvas.addEventListener(ev, end);
  }

  // wireFilters drags whichever side-chain filter thumb is nearer.
  wireFilters(pid) {
    const store = this.store;
    let d = null;
    const [lo, hi] = FILTER;
    const toPos = (v) => logToPos(v, lo, hi);
    const fromPos = (p) => posToLog(p, lo, hi);
    this.scTrack.addEventListener("pointerdown", (e) => {
      if (e.button > 0 || d) return;
      const r = this.scTrack.getBoundingClientRect();
      const at = (e.clientX - r.left) / r.width;
      const hpf = store.value(pid("key.hpf.freq"));
      const lpf = store.value(pid("key.lpf.freq"));
      const which = Math.abs(at - toPos(hpf ?? lo)) <= Math.abs(at - toPos(lpf ?? hi)) ? "hpf" : "lpf";
      const id = pid(`key.${which}.freq`);
      if (!id || !store.grab(id)) return;
      e.preventDefault();
      this.scTrack.setPointerCapture(e.pointerId);
      d = { id, pointer: e.pointerId, x: e.clientX, start: store.value(id), travel: r.width };
    });
    this.scTrack.addEventListener("pointermove", (e) => {
      if (!d || e.pointerId !== d.pointer) return;
      store.move(d.id, dragByPos(d.start, e.clientX - d.x, d.travel, toPos, fromPos, this.fine()));
    });
    const end = (e) => {
      if (!d || e.pointerId !== d.pointer) return;
      store.release(d.id);
      d = null;
    };
    for (const ev of ["pointerup", "pointercancel", "lostpointercapture"]) this.scTrack.addEventListener(ev, end);
  }

  render() {
    const store = this.store;
    const ch = this.channel();
    const pid = (part) => this.id(this.proc + "." + part);
    const read = ch !== "" && store.has(pid("threshold"));
    this.renderControls(read);
    const tabID = ch ? ch + ".key.tab" : "";
    this.keyTab.hidden = !(tabID && store.has(tabID) && store.value(tabID) !== this.proc && !store.has(pid("key.on")));
    this.keyTab.disabled = !this.keyTab.hidden && !store.canWrite(tabID);
    this.keyTab.classList.toggle("pending", !!tabID && store.has(tabID) && store.pending(tabID));
    this.unread.textContent = read ? "" : "The console has not shown this channel's " + (this.proc === "comp" ? "Comp/Lim" : "Exp/Gate") + " yet.";
    this.unread.hidden = !ch || read;
    const p = this.params();
    this.modeTag.textContent = mode(this.proc, p.ratio);
    this.modeTag.classList.toggle("on", store.value(pid("on")) === true);
    if (this.source) {
      const src = store.value(pid("key.source"));
      this.source.textContent = typeof src === "string" ? "KEY: " + src : "KEY: —";
    }
    const [lo, hi] = FILTER;
    for (const [thumb, out, part, on] of [
      [this.hpfThumb, this.hpfOut, "key.hpf.freq", "key.hpf.on"],
      [this.lpfThumb, this.lpfOut, "key.lpf.freq", "key.lpf.on"],
    ]) {
      const v = store.value(pid(part));
      const has = typeof v === "number";
      thumb.hidden = !has;
      thumb.style.setProperty("--pos", String(has ? logToPos(v, lo, hi) : 0));
      thumb.classList.toggle("on", store.value(pid(on)) === true);
      thumb.classList.toggle("held", has && store.held(pid(part)));
      out.textContent = has ? formatHz(v) : "—";
    }
    const hp = store.value(pid("key.hpf.freq"));
    const lp = store.value(pid("key.lpf.freq"));
    this.scTrack.style.setProperty("--lo", String(logToPos(typeof hp === "number" ? hp : lo, lo, hi)));
    this.scTrack.style.setProperty("--hi", String(logToPos(typeof lp === "number" ? lp : hi, lo, hi)));
    this.drawGraph();
  }

  // tick moves the meters and the graph's live dot; the CHANNEL view
  // calls it on every animation frame while this section is open.
  tick(now) {
    const dt = this.lastTick ? now - this.lastTick : 16;
    this.lastTick = now;
    const ch = this.channel();
    const step = ch ? this.levels.step(ch, now, dt) : undefined;
    this.level = step ? meterDb(step.shown) : -Infinity;
    if (step && step.shown <= 0.001) this.level = -Infinity;
    const dyn = this.levels.dyn;
    const target = dyn && dyn.strip === ch && !this.levels.stale ? Math.max(0, dyn[this.proc] ?? 0) : 0;
    // Gain reduction comes in fast and goes out slowly, as a meter does.
    const k = target > this.gr ? Math.min(1, dt / 20) : Math.min(1, dt / 250);
    this.gr += (target - this.gr) * k;
    this.drawGraph();
    this.drawMeters();
  }

  // size fits a canvas's backing store to its box.
  size(canvas) {
    const dpr = window.devicePixelRatio || 1;
    const w = Math.max(1, Math.round(canvas.clientWidth * dpr));
    const h = Math.max(1, Math.round(canvas.clientHeight * dpr));
    if (canvas.width !== w || canvas.height !== h) {
      canvas.width = w;
      canvas.height = h;
    }
    return { w, h, dpr };
  }

  drawGraph() {
    const ctx = this.ctx;
    const { w, h, dpr } = this.size(this.canvas);
    const css = getComputedStyle(this.root);
    const color = (name, fallback) => css.getPropertyValue(name).trim() || fallback;
    const [g0, g1] = GRAPH;
    const x = (db) => ((db - g0) / (g1 - g0)) * w;
    const y = (db) => h - ((db - g0) / (g1 - g0)) * h;
    ctx.clearRect(0, 0, w, h);
    ctx.fillStyle = color("--slot", "#15171a");
    ctx.fillRect(0, 0, w, h);
    ctx.strokeStyle = color("--outline", "#333");
    ctx.lineWidth = 1;
    ctx.fillStyle = color("--text-dim", "#888");
    ctx.font = `${12 * dpr}px system-ui, sans-serif`;
    for (let db = -70; db <= 10; db += 10) {
      ctx.beginPath();
      ctx.moveTo(x(db), 0);
      ctx.lineTo(x(db), h);
      ctx.moveTo(0, y(db));
      ctx.lineTo(w, y(db));
      ctx.stroke();
      ctx.fillText(String(db), x(db) + 3 * dpr, h - 5 * dpr);
      ctx.fillText(String(db), 4 * dpr, y(db) - 4 * dpr);
    }
    // The unity line, faint, then the curve.
    ctx.strokeStyle = color("--text-dim", "#666");
    ctx.globalAlpha = 0.35;
    ctx.beginPath();
    ctx.moveTo(x(g0), y(g0));
    ctx.lineTo(x(g1), y(g1));
    ctx.stroke();
    ctx.globalAlpha = 1;
    const p = this.params();
    const on = this.store.value(this.id(this.proc + ".on")) === true;
    ctx.beginPath();
    for (let i = 0; i <= 200; i++) {
      const lin = g0 + ((g1 - g0) * i) / 200;
      const out = curve(this.proc, p, lin);
      if (i === 0) ctx.moveTo(x(lin), y(out));
      else ctx.lineTo(x(lin), y(out));
    }
    ctx.lineTo(w, h);
    ctx.lineTo(0, h);
    ctx.closePath();
    ctx.fillStyle = "rgba(255,255,255,0.06)";
    ctx.fill();
    ctx.beginPath();
    for (let i = 0; i <= 200; i++) {
      const lin = g0 + ((g1 - g0) * i) / 200;
      const out = curve(this.proc, p, lin);
      if (i === 0) ctx.moveTo(x(lin), y(out));
      else ctx.lineTo(x(lin), y(out));
    }
    ctx.strokeStyle = on ? color("--text", "#ddd") : color("--text-dim", "#777");
    ctx.lineWidth = 2 * dpr;
    ctx.globalAlpha = on ? 1 : 0.6;
    ctx.stroke();
    ctx.globalAlpha = 1;
    // The threshold handle.
    const tx = x(p.threshold);
    const ty = y(curve(this.proc, p, p.threshold));
    ctx.beginPath();
    ctx.arc(tx, ty, 18 * dpr, 0, Math.PI * 2);
    ctx.fillStyle = "rgba(255,255,255,0.12)";
    ctx.fill();
    ctx.strokeStyle = color("--text", "#ccc");
    ctx.lineWidth = 1.5 * dpr;
    ctx.stroke();
    ctx.beginPath();
    ctx.arc(tx, ty, 3 * dpr, 0, Math.PI * 2);
    ctx.stroke();
    // The live dot: where the channel's signal sits on the curve.
    if (Number.isFinite(this.level) && this.level > g0) {
      const lv = Math.min(this.level, g1);
      ctx.beginPath();
      ctx.arc(x(lv), y(curve(this.proc, p, lv)), 6 * dpr, 0, Math.PI * 2);
      ctx.fillStyle = color("--led", "#7fd07f");
      ctx.fill();
    }
  }

  drawMeters() {
    const ctx = this.mctx;
    const { w, h, dpr } = this.size(this.meterCanvas);
    const css = getComputedStyle(this.root);
    const color = (name, fallback) => css.getPropertyValue(name).trim() || fallback;
    ctx.clearRect(0, 0, w, h);
    const bar = Math.floor((w - 6 * dpr) / 2);
    // Level, on the graph's scale.
    const [g0, g1] = GRAPH;
    ctx.fillStyle = color("--slot", "#15171a");
    ctx.fillRect(0, 0, bar, h);
    ctx.fillRect(w - bar, 0, bar, h);
    if (Number.isFinite(this.level) && this.level > g0) {
      const top = h - ((Math.min(this.level, g1) - g0) / (g1 - g0)) * h;
      ctx.fillStyle = this.level >= 0 ? color("--warn", "#e0b030") : color("--led", "#5fbf5f");
      ctx.fillRect(0, top, bar, h - top);
    }
    // Gain reduction, falling from the top.
    const max = LAYOUT[this.proc].grMax;
    const depth = (Math.min(this.gr, max) / max) * h;
    if (depth > 0.5) {
      ctx.fillStyle = "#e0603a";
      ctx.fillRect(w - bar, 0, bar, depth);
    }
    ctx.fillStyle = color("--text-dim", "#888");
    ctx.font = `${10 * dpr}px system-ui, sans-serif`;
    ctx.fillText("GR", w - bar, h - 3 * dpr);
    this.meterCanvas.setAttribute("aria-valuetext", `gain reduction ${this.gr.toFixed(1)} dB`);
  }
}
