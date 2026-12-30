// The CHANNEL view (specs 42, 45 and 47): the strip selected on the
// console, with its fader beside its sections: INPUT (for now the
// strip's colour) and a graph of its EQ.
//
// There is one selected channel, the console's: the view shows whatever
// "console.selected" names, whoever selected it.

import { MixView } from "./mix.js";
import { tintOf, onTint } from "./tint.js";
import { InputPanel } from "./input.js";
import { DynPanel } from "./dynamics.js";
import { BANDS, GAIN_MAX, HPF_MAX, freqToX, xToFreq, gainToY, dragFreq, dragGain, dragQ, qToPos, curveDb, bandDb, formatFreq, formatGain, formatQ } from "./eq.js";

const doubleTapMs = 320;
const reach = 30; // how near a handle a finger must land, in pixels
const handleR = 13;
const pad = { left: 34, right: 10, top: 10, bottom: 20 };
const freqMarks = [50, 100, 200, 500, 1000, 2000, 5000, 10000];
const short = { hpf: "HP", lo: "L", lomid: "LM", himid: "HM", hi: "H" };

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

function button(cls, text, title) {
  const b = el("button", cls, text);
  b.type = "button";
  if (title) b.title = title;
  return b;
}

export class ChannelView {
  constructor(root, store, levels) {
    this.root = root;
    this.store = store;
    this.fine = false;
    this.band = "lomid"; // the band the controls under the graph are for
    this.section = "eq"; // the section shown: "input", "eq", "comp" or "gate"
    this.drags = new Map(); // pointer id -> the handle it is moving
    this.lastTap = { time: 0, band: "", x: 0, y: 0 };
    this.dirty = true;
    this.raf = 0;
    this.frame = this.frame.bind(this);

    // The strip: a MIX bay limited to the selected channel, so its
    // fader, mute, solo, pan and meter are the same code as MIX's.
    const strip = el("div", "chan-strip");
    strip.append(el("div", "aux-picker"), el("div", "bay"), el("div", "master"));
    strip.firstChild.hidden = true;
    this.strip = new MixView(strip, store, levels, { only: () => this.channel() });

    // The channel's sections. Others appear when they are built.
    const rail = el("nav", "chan-rail");
    rail.setAttribute("aria-label", "Channel sections");
    this.tabs = new Map();
    for (const [key, label] of [["input", "INPUT"], ["eq", "EQ"], ["comp", "COMP"], ["gate", "GATE"]]) {
      const t = button("", label);
      t.onclick = () => this.showSection(key);
      this.tabs.set(key, t);
      rail.append(t);
    }

    const main = el("div", "chan-main");
    const head = el("header", "chan-head");
    this.title = el("h2", "chan-title");
    this.num = el("span", "num");
    this.name = el("span", "name");
    this.title.append(this.num, this.name);
    this.readout = el("output", "eq-readout");
    this.eqIn = button("eq-in", "EQ IN", "Switch the whole EQ in or out");
    this.analog = button("eq-analog", "ANALOG", "The console's analogue EQ model");
    head.append(this.title, this.readout, this.analog, this.eqIn);

    this.empty = el("p", "chan-empty");
    this.graph = el("div", "eq-graph");
    this.canvas = el("canvas");
    this.canvas.setAttribute("role", "img");
    this.canvas.setAttribute("aria-label", "EQ curve");
    this.graph.append(this.canvas);
    this.ctx = this.canvas.getContext("2d");

    this.controls = el("div", "eq-controls");
    const bands = el("div", "eq-bands");
    bands.setAttribute("role", "group");
    bands.setAttribute("aria-label", "Band");
    this.bandButtons = new Map();
    for (const b of BANDS) {
      const bt = button("", b.label);
      bt.style.setProperty("--band", `var(--band-${b.key})`);
      bt.onclick = () => this.selectBand(b.key);
      this.bandButtons.set(b.key, bt);
      bands.append(bt);
    }
    this.bandIn = button("band-in", "IN", "Switch this band in or out");
    this.shelf = button("band-shelf", "SHELF", "Shelf or bell");
    this.q = el("div", "q-slider");
    this.q.setAttribute("role", "slider");
    this.q.setAttribute("aria-label", "Q");
    const track = el("div", "q-track");
    track.append(el("div", "q-thumb"));
    this.q.append(el("span", "q-label", "Q"), track);
    this.controls.append(bands, this.bandIn, this.shelf, this.q);

    // INPUT: the channel's input section and its colour.
    this.input = el("div", "chan-input");
    this.inputPanel = new InputPanel(this.input, store, { id: (part) => this.id(part), channel: () => this.channel(), fine: () => this.fine });
    onTint(() => (this.dirty = true));

    // COMP and GATE: the built-in dynamics (specs 49 and 50).
    this.dyn = new Map();
    for (const proc of ["comp", "gate"]) {
      const box = el("div", "chan-dyn");
      const panel = new DynPanel(box, store, levels, { id: (part) => this.id(part), channel: () => this.channel(), fine: () => this.fine, proc });
      this.dyn.set(proc, { box, panel });
    }

    main.append(head, this.empty, this.graph, this.controls, this.input, ...[...this.dyn.values()].map((d) => d.box));
    root.append(strip, rail, main);

    this.toggle(this.eqIn, () => this.id("eq.on"));
    this.toggle(this.analog, () => this.id("eq.analog"));
    this.toggle(this.bandIn, () => this.id(this.spec().id + ".on"));
    this.toggle(this.shelf, () => (this.spec().shelf ? this.id(this.spec().id + ".shelf") : ""));
    this.wireGraph();
    this.wireQ();
    new ResizeObserver(() => this.resize()).observe(this.graph);
    document.fonts?.ready.then(() => (this.dirty = true));
  }

  // channel is the selected strip if it is an input channel, else "".
  channel() {
    const sel = this.store.value("console.selected");
    return typeof sel === "string" && sel.startsWith("in.") ? sel : "";
  }

  // id is a control of the selected channel: id("eq.hi.gain").
  id(part) {
    const ch = this.channel();
    return ch && part ? ch + "." + part : "";
  }

  spec() {
    return BANDS.find((b) => b.key === this.band);
  }

  showSection(key) {
    if (this.section === key) return;
    this.section = key;
    this.dirty = true;
  }

  setFine(on) {
    this.fine = on;
    this.strip.setFine(on);
  }

  // The drawer's bank buttons have nothing to scroll here.
  banks() {
    return [];
  }
  selectBank() {}

  lockChanged() {
    this.strip.lockChanged();
    this.dirty = true;
  }

  rebuild() {
    this.strip.rebuild();
    this.dirty = true;
  }

  // controlChanged is called for every control whose shown value or
  // pending state changed.
  controlChanged(id) {
    if (id === "console.selected") {
      for (const d of this.drags.values()) this.endDrag(d);
      this.drags.clear();
      this.strip.rebuild();
      this.dirty = true;
      return;
    }
    if (/^group\.\d+\.name$/.test(id)) this.dirty = true; // INPUT's bus buttons show group names
    const ch = this.channel();
    if (!ch || !id.startsWith(ch + ".")) return;
    this.strip.controlChanged(id);
    this.dirty = true;
  }

  start() {
    this.strip.start();
    this.strip.rebuild();
    this.resize();
    if (!this.raf) this.raf = requestAnimationFrame(this.frame);
  }

  stop() {
    this.strip.stop();
    cancelAnimationFrame(this.raf);
    this.raf = 0;
  }

  frame(now) {
    if (this.dirty) {
      this.dirty = false;
      this.render();
    }
    const dyn = this.dyn.get(this.section);
    if (dyn && this.channel()) dyn.panel.tick(now ?? performance.now());
    this.raf = requestAnimationFrame(this.frame);
  }

  // bands reads the selected channel's EQ from the store. A band the
  // console has not shown yet has no frequency and is left out.
  bands() {
    const v = (part) => this.store.value(this.id(part));
    const out = [];
    for (const b of BANDS) {
      const freq = v(b.id + ".freq");
      if (typeof freq !== "number") continue;
      if (b.type === "hpf") {
        out.push({ key: b.key, type: "hpf", freq, gain: 0, q: 0, on: v(b.id + ".on") === true });
        continue;
      }
      // In analog mode the Hi and Lo bands are always shelves.
      const type = b.shelf && (v("eq.analog") === true || v(b.id + ".shelf") === true) ? b.shelf : "bell";
      out.push({ key: b.key, type, freq, gain: v(b.id + ".gain") ?? 0, q: v(b.id + ".q") ?? 1, on: v(b.id + ".on") !== false });
    }
    return out;
  }

  selectBand(key) {
    if (this.band === key) return;
    this.band = key;
    this.dirty = true;
  }

  // toggle wires a button to a true/false control.
  toggle(b, idOf) {
    b.onclick = () => {
      const id = idOf();
      if (id) this.store.tap(id, this.store.value(id) !== true);
    };
    b.idOf = idOf;
  }

  renderToggle(b) {
    const id = b.idOf();
    const has = id !== "" && this.store.has(id);
    b.disabled = !has || !this.store.canWrite(id);
    b.setAttribute("aria-pressed", String(has && this.store.value(id) === true));
    b.classList.toggle("pending", has && this.store.pending(id));
  }

  render() {
    const store = this.store;
    const ch = this.channel();
    const sel = store.value("console.selected");
    this.num.textContent = ch ? ch.slice(3).padStart(2, "0") : "";
    this.name.textContent = ch ? (store.value(ch + ".name") ?? "") : "";
    const bands = ch ? this.bands() : [];
    let why = "";
    if (!ch) why = sel ? "The strip selected on the console is not an input channel." : "No channel is selected. Tap a channel's name in MIX, or select an input channel on the console.";
    else if (!bands.length) why = "The console has not shown this channel's EQ yet.";
    const eqShown = this.section === "eq";
    for (const [key, t] of this.tabs) {
      if (key === this.section) t.setAttribute("aria-current", "page");
      else t.removeAttribute("aria-current");
    }
    const tint = ch ? tintOf(ch) : "";
    this.title.classList.toggle("tinted", !!tint);
    if (tint) this.title.style.setProperty("--tint", tint);
    this.input.hidden = !ch || this.section !== "input";
    if (ch && this.section === "input") {
      why = "";
      this.inputPanel.render();
    }
    for (const [proc, d] of this.dyn) {
      d.box.hidden = !ch || this.section !== proc;
      if (ch && this.section === proc) {
        why = "";
        d.panel.render();
      }
    }
    this.empty.textContent = why;
    this.empty.hidden = !why;
    this.graph.hidden = !ch || !eqShown;
    this.controls.hidden = !ch || !eqShown;
    this.eqIn.hidden = !ch || !eqShown;
    this.analog.hidden = !ch || !eqShown;
    if (!ch || !eqShown) {
      this.readout.textContent = "";
      return;
    }
    if (!bands.some((b) => b.key === this.band) && bands.length) this.band = bands[Math.min(2, bands.length - 1)].key;

    const cur = bands.find((b) => b.key === this.band);
    const spec = this.spec();
    this.readout.textContent = !cur ? "" : cur.type === "hpf" ? `${formatFreq(cur.freq)}   ${cur.on ? "IN" : "OUT"}` : `${formatFreq(cur.freq)}   ${formatGain(cur.gain)}   ${formatQ(cur.q)}`;
    this.readout.style.setProperty("--band", `var(--band-${this.band})`);
    for (const [key, b] of this.bandButtons) {
      b.setAttribute("aria-pressed", String(key === this.band));
      b.disabled = !bands.some((x) => x.key === key);
    }
    for (const b of [this.eqIn, this.analog, this.bandIn, this.shelf]) this.renderToggle(b);
    this.shelf.hidden = !spec.shelf;
    const qid = spec.type === "hpf" ? "" : this.id(spec.id + ".q");
    const hasQ = qid !== "" && store.has(qid);
    this.q.classList.toggle("none", !hasQ);
    this.q.classList.toggle("held", hasQ && store.held(qid));
    this.q.style.setProperty("--pos", String(hasQ ? qToPos(store.value(qid)) : 0));
    this.q.style.setProperty("--band", `var(--band-${this.band})`);
    this.q.setAttribute("aria-valuetext", hasQ ? formatQ(store.value(qid)) : "");
    this.draw(bands);
  }

  // ---- The graph ----

  resize() {
    const w = this.graph.clientWidth;
    const h = this.graph.clientHeight;
    if (!w || !h) return;
    const dpr = window.devicePixelRatio || 1;
    this.w = w;
    this.h = h;
    this.canvas.width = Math.round(w * dpr);
    this.canvas.height = Math.round(h * dpr);
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    const css = getComputedStyle(this.root);
    const c = (name) => css.getPropertyValue(name).trim();
    this.colors = { bg: c("--eq-bg"), text: c("--text"), dim: c("--text-dim"), grid: c("--meter-off"), band: {} };
    for (const b of BANDS) this.colors.band[b.key] = c("--band-" + b.key);
    this.font = `500 12px ${c("--font-label")}`;
    this.dirty = true;
  }

  // plot is the part of the canvas inside the axes.
  plot() {
    return { x: pad.left, y: pad.top, w: Math.max(1, this.w - pad.left - pad.right), h: Math.max(1, this.h - pad.top - pad.bottom) };
  }

  // at is where a band's handle sits.
  at(band, p = this.plot()) {
    return { x: p.x + freqToX(band.freq) * p.w, y: p.y + gainToY(band.type === "hpf" ? 0 : band.gain) * p.h };
  }

  draw(bands) {
    if (!this.w || !this.colors) return;
    const ctx = this.ctx;
    const col = this.colors;
    const p = this.plot();
    ctx.clearRect(0, 0, this.w, this.h);
    ctx.fillStyle = col.bg;
    ctx.fillRect(p.x, p.y, p.w, p.h);

    // Grid: every 6 dB, and the 1-2-5 frequencies with the rest of each
    // decade fainter.
    ctx.font = this.font;
    ctx.lineWidth = 1;
    ctx.textBaseline = "middle";
    ctx.textAlign = "right";
    for (let db = -GAIN_MAX; db <= GAIN_MAX; db += 6) {
      const y = Math.round(p.y + gainToY(db) * p.h) + 0.5;
      ctx.strokeStyle = col.grid;
      ctx.globalAlpha = db === 0 ? 1 : 0.6;
      ctx.beginPath();
      ctx.moveTo(p.x, y);
      ctx.lineTo(p.x + p.w, y);
      ctx.stroke();
      ctx.globalAlpha = 1;
      ctx.fillStyle = col.dim;
      ctx.fillText(db > 0 ? "+" + db : String(db), p.x - 6, y);
    }
    ctx.textAlign = "center";
    ctx.textBaseline = "top";
    for (let decade = 10; decade <= 10000; decade *= 10) {
      for (let m = 1; m <= 9; m++) {
        const f = decade * m;
        if (f < 20 || f > 20000) continue;
        const x = Math.round(p.x + freqToX(f) * p.w) + 0.5;
        const major = freqMarks.includes(f);
        ctx.strokeStyle = col.grid;
        ctx.globalAlpha = major ? 0.9 : 0.35;
        ctx.beginPath();
        ctx.moveTo(x, p.y);
        ctx.lineTo(x, p.y + p.h);
        ctx.stroke();
        ctx.globalAlpha = 1;
        if (major) {
          ctx.fillStyle = col.dim;
          ctx.fillText(f >= 1000 ? f / 1000 + "k" : String(f), x, p.y + p.h + 4);
        }
      }
    }
    if (!bands.length) return;

    const eqOn = this.store.value(this.id("eq.on")) !== false;
    // The high-pass is in the channel's input section: the EQ's own
    // switch does not take it out.
    const live = bands.filter((b) => b.on && (b.type === "hpf" || eqOn));
    const yOf = (db) => p.y + gainToY(db) * p.h;
    ctx.save();
    ctx.beginPath();
    ctx.rect(p.x, p.y, p.w, p.h);
    ctx.clip();

    // The selected band's own curve, shaded.
    const cur = bands.find((b) => b.key === this.band);
    if (cur && cur.on) {
      ctx.beginPath();
      ctx.moveTo(p.x, yOf(0));
      for (let px = 0; px <= p.w; px += 2) ctx.lineTo(p.x + px, yOf(bandDb(cur, xToFreq(px / p.w))));
      ctx.lineTo(p.x + p.w, yOf(0));
      ctx.closePath();
      ctx.globalAlpha = 0.22;
      ctx.fillStyle = col.band[cur.key];
      ctx.fill();
      ctx.globalAlpha = 1;
    }
    // Every band together.
    ctx.beginPath();
    for (let px = 0; px <= p.w; px += 2) {
      const y = yOf(curveDb(live, xToFreq(px / p.w)));
      if (px === 0) ctx.moveTo(p.x, y);
      else ctx.lineTo(p.x + px, y);
    }
    ctx.strokeStyle = col.text;
    ctx.globalAlpha = eqOn ? 1 : 0.4;
    ctx.lineWidth = 2;
    ctx.lineJoin = "round";
    ctx.stroke();
    ctx.globalAlpha = 1;
    ctx.restore();

    // Handles, the selected one last so it is on top.
    ctx.textAlign = "center";
    ctx.textBaseline = "middle";
    ctx.font = this.font.replace("500 12px", "600 11px");
    for (const b of [...bands.filter((x) => x.key !== this.band), ...bands.filter((x) => x.key === this.band)]) {
      const { x, y } = this.at(b, p);
      const color = col.band[b.key];
      const selected = b.key === this.band;
      if (selected) {
        ctx.beginPath();
        ctx.arc(x, y, handleR + 6, 0, 2 * Math.PI);
        ctx.globalAlpha = 0.3;
        ctx.fillStyle = color;
        ctx.fill();
        ctx.globalAlpha = 1;
      }
      ctx.beginPath();
      ctx.arc(x, y, handleR, 0, 2 * Math.PI);
      ctx.fillStyle = b.on ? color : col.bg; // a band that is out is hollow
      ctx.fill();
      ctx.lineWidth = 2;
      ctx.strokeStyle = color;
      ctx.stroke();
      ctx.fillStyle = b.on ? "#0d0f10" : color;
      ctx.fillText(short[b.key], x, y + 0.5);
    }
  }

  // wireGraph makes the handles draggable. Each finger moves its own
  // handle by its travel from where it landed.
  wireGraph() {
    const c = this.canvas;
    const store = this.store;
    c.addEventListener("pointerdown", (e) => {
      if (e.button > 0) return;
      e.preventDefault();
      const box = c.getBoundingClientRect();
      const x = e.clientX - box.left;
      const y = e.clientY - box.top;
      const p = this.plot();
      let hit = null;
      let best = reach;
      for (const b of this.bands()) {
        const at = this.at(b, p);
        const d = Math.hypot(at.x - x, at.y - y) - (b.key === this.band ? 0.5 : 0); // the selected one wins a tie
        if (d < best) {
          best = d;
          hit = b;
        }
      }
      if (!hit || [...this.drags.values()].some((d) => d.key === hit.key)) return;
      this.selectBand(hit.key);
      this.dirty = true;
      const spec = BANDS.find((b) => b.key === hit.key);
      const freq = this.id(spec.id + ".freq");
      const gain = spec.type === "hpf" ? "" : this.id(spec.id + ".gain");
      // A second tap on the same handle sets its gain to 0 dB.
      const t = this.lastTap;
      if (gain && e.timeStamp - t.time < doubleTapMs && t.band === hit.key && Math.hypot(e.clientX - t.x, e.clientY - t.y) < reach) {
        t.time = 0;
        store.tap(gain, 0);
        return;
      }
      this.lastTap = { time: e.timeStamp, band: hit.key, x: e.clientX, y: e.clientY };
      const drag = { key: hit.key, x: e.clientX, y: e.clientY, f0: hit.freq, g0: hit.gain, w: p.w, h: p.h, freq: store.grab(freq) ? freq : "", gain: gain && store.grab(gain) ? gain : "" };
      if (!drag.freq && !drag.gain) return;
      c.setPointerCapture(e.pointerId);
      this.drags.set(e.pointerId, drag);
    });
    c.addEventListener("pointermove", (e) => {
      const d = this.drags.get(e.pointerId);
      if (!d) return;
      if (d.freq) store.move(d.freq, dragFreq(d.f0, e.clientX - d.x, d.w, this.fine, d.key === "hpf" ? HPF_MAX : undefined));
      if (d.gain) store.move(d.gain, dragGain(d.g0, d.y - e.clientY, d.h, this.fine));
    });
    const end = (e) => {
      const d = this.drags.get(e.pointerId);
      if (!d) return;
      this.drags.delete(e.pointerId);
      this.endDrag(d);
    };
    c.addEventListener("pointerup", end);
    c.addEventListener("pointercancel", end);
    c.addEventListener("lostpointercapture", end);
  }

  endDrag(d) {
    if (d.freq) this.store.release(d.freq);
    if (d.gain) this.store.release(d.gain);
  }

  // wireQ makes the Q slider draggable, by travel as a fader is.
  wireQ() {
    const store = this.store;
    let drag = null;
    const end = (e) => {
      if (!drag || e.pointerId !== drag.pointer) return;
      const id = drag.id;
      drag = null;
      store.release(id);
    };
    this.q.addEventListener("pointerdown", (e) => {
      if (e.button > 0 || drag) return;
      e.preventDefault();
      const spec = this.spec();
      const id = spec.type === "hpf" ? "" : this.id(spec.id + ".q");
      if (!id || !store.grab(id)) return;
      this.q.setPointerCapture(e.pointerId);
      drag = { id, pointer: e.pointerId, x: e.clientX, start: store.value(id), travel: this.q.querySelector(".q-track").clientWidth };
    });
    this.q.addEventListener("pointermove", (e) => {
      if (!drag || e.pointerId !== drag.pointer) return;
      store.move(drag.id, dragQ(drag.start, e.clientX - drag.x, drag.travel, this.fine));
    });
    this.q.addEventListener("pointerup", end);
    this.q.addEventListener("pointercancel", end);
    this.q.addEventListener("lostpointercapture", end);
  }
}
