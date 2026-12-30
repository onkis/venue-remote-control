// The INPUT section of the CHANNEL view (draft for specs 34, 35 and 47):
// the selected channel's preamp, delay, pan, direct out, bus assignment
// and colour. The layout follows the console's own Input panel.
//
// The console's input fields are not read yet, so on the console these
// controls show but are disabled; the demo has them all.

import { PALETTE, tintOf, pickTint, onTint } from "./tint.js";
import { FINE, dragPan, formatPan } from "./fader.js";

// Ranges from the VENUE Profile Guide, chapter 7. Mic inputs (analog
// stage inputs, the ones with 48V and PAD) have +10 to +60 dB of gain;
// analog line and digital inputs -20 to +18 dB.
export const MIC_GAIN = [10, 60];
export const LINE_GAIN = [-20, 18];
export const DELAY_MAX = 250;
// Feet of sound travel per millisecond, for the delay's second readout.
export const FT_PER_MS = 1.13; // the console's own: 250 ms shows as 282.5 f
const holdMs = 600; // how long 48V must be held to switch
const doubleTapMs = 320;

const clamp = (v, lo, hi) => (v < lo ? lo : v > hi ? hi : v);
const round1 = (v) => Math.round(v * 10) / 10;

// Gain runs linearly over the input's range: MIC_GAIN, or LINE_GAIN.
export const gainToPos = (db, [lo, hi] = MIC_GAIN) => clamp((db - lo) / (hi - lo), 0, 1);
export const posToGain = (pos, [lo, hi] = MIC_GAIN) => round1(lo + clamp(pos, 0, 1) * (hi - lo));
export function formatInputGain(db) {
  if (db === undefined || db === null) return "";
  const text = (db > 0 ? "+" : "") + db.toFixed(1);
  return (text === "-0.0" ? "0.0" : text) + " dB";
}

// Delay runs on a square-root scale, so the first few milliseconds,
// the ones used to line up a source, get the most travel.
export const delayToPos = (ms) => Math.sqrt(clamp(ms, 0, DELAY_MAX) / DELAY_MAX);
export const posToDelay = (pos) => round1(clamp(pos, 0, 1) ** 2 * DELAY_MAX);
// A stereo channel's RIGHT OFFSET runs linearly over ±OFFSET_MAX dB.
export const OFFSET_MAX = 20;
export const offsetToPos = (db) => clamp((db + OFFSET_MAX) / (2 * OFFSET_MAX), 0, 1);
export const posToOffset = (pos) => round1(clamp(pos, 0, 1) * 2 * OFFSET_MAX - OFFSET_MAX);
export function formatOffset(db) {
  if (db === undefined || db === null) return "";
  const text = (db > 0 ? "+" : "") + db.toFixed(1);
  return (text === "-0.0" ? "0.0" : text) + " dB";
}

// A stereo channel's width runs from full reversed L-R through mono,
// the centre, to full L-R (the Guide). The numbers, -100 to 100, are
// the console's: it shows "Mono" at 0, "Stereo" at 100, "RvrStr" at
// -100 and the signed number between ("+50").
export const widthToPos = (w) => clamp((w + 100) / 200, 0, 1);
export const posToWidth = (pos) => Math.round(clamp(pos, 0, 1) * 200 - 100);
export function formatWidth(w) {
  if (w === undefined || w === null) return "";
  if (w === 0) return "Mono";
  if (w === 100) return "Stereo";
  if (w === -100) return "RvrStr";
  return w > 0 ? "+" + w : String(w);
}

// formatDelay shows the delay in feet, as the console does (a
// console-wide setting), then in milliseconds.
export function formatDelay(ms) {
  return ms === undefined || ms === null ? "" : (ms * FT_PER_MS).toFixed(1) + " ft · " + ms.toFixed(1) + " ms";
}

// dragByPos moves a value whose slider position is toPos(value) by
// pixels of a travel pixels wide.
export function dragByPos(start, pixels, travel, toPos, fromPos, fine = false) {
  if (!(travel > 0)) return start;
  return fromPos(toPos(start) + pixels / travel / (fine ? FINE : 1));
}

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

function card(title, cls) {
  const c = el("section", "in-card " + (cls ?? ""));
  c.append(el("h3", "", title));
  return c;
}

export class InputPanel {
  // id(part) is a control of the selected channel ("" for none);
  // channel() is the selected channel's strip id.
  constructor(root, store, { id, channel, fine }) {
    this.root = root;
    this.store = store;
    this.id = id;
    this.channel = channel;
    this.fine = fine;
    this.toggles = [];
    this.sliders = [];

    // PREAMP: where the channel comes from, gain, and the switches
    // beside it on the console. A stereo channel adds RIGHT OFFSET; a
    // line input in the FOH rack has no 48V or PAD.
    const pre = card("PREAMP", "in-pre");
    const srow = el("div", "in-row in-src-row");
    this.source = el("output", "in-source");
    this.source.title = "The input the channel is patched from, set in the console's Patchbay";
    this.stereoTag = el("span", "in-stereo-tag", "STEREO");
    srow.append(el("span", "in-label", "SOURCE"), this.source, this.stereoTag);
    this.range = MIC_GAIN; // the selected channel's gain range, set in render
    this.gain = this.slider("GAIN", () => this.id("input.gain"), { toPos: (v) => gainToPos(v, this.range), fromPos: (p) => posToGain(p, this.range), format: formatInputGain });
    this.offset = this.slider("R OFFS", () => this.id("input.offset"), { toPos: offsetToPos, fromPos: posToOffset, format: formatOffset, reset: 0, center: true, optional: true });
    this.offset.title = "RIGHT OFFSET: the right side's gain against the left's";
    const sw = el("div", "in-row");
    this.phantom = this.toggle(button("in-48v", "48V", "Hold to switch phantom power"), () => this.id("input.phantom"), { hold: true, optional: true });
    this.pad = this.toggle(button("in-pad", "PAD", "Input pad"), () => this.id("input.pad"), { optional: true });
    this.phase = this.toggle(button("in-phase", "Ø", "Polarity: invert the signal"), () => this.id("input.phase"));
    this.phase.setAttribute("aria-label", "Polarity");
    // GUESS: Gain Guess. One click and the console sets gain (and pad)
    // straight away so the signal reaches 0 dB; it lights only until done.
    this.guess = this.toggle(button("in-guess", "GUESS", "Gain Guess: set the gain from the signal now"), () => this.id("input.guess"), { momentary: true });
    sw.append(this.phantom, this.pad, this.phase, this.guess);
    this.holdNote = el("p", "in-note", "");
    pre.append(srow, this.gain, this.offset, sw, this.holdNote);

    // DELAY
    const delay = card("DELAY", "in-delay");
    const drow = el("div", "in-row");
    const delayIn = this.toggle(button("in-on", "IN", "Switch the delay in or out"), () => this.id("delay.on"));
    drow.append(delayIn);
    this.delay = this.slider("TIME", () => this.id("delay.ms"), { toPos: delayToPos, fromPos: posToDelay, format: formatDelay, reset: 0 });
    delay.append(this.delay, drow);

    // PAN: the same control as the strip's. A stereo channel's is the
    // balance, beside its width, as on the console's Bal/Width.
    const pan = card("PAN", "in-pan");
    this.panTitle = pan.firstChild;
    this.pan = this.slider("BAL", () => this.id("pan"), {
      toPos: (v) => (v + 100) / 200,
      fromPos: (p) => Math.round(clamp(p, 0, 1) * 200 - 100),
      drag: (start, dx, travel, fine) => dragPan(start, dx, travel, fine),
      format: formatPan,
      reset: 0,
      center: true,
    });
    this.width = this.slider("WIDTH", () => this.id("input.width"), { toPos: widthToPos, fromPos: posToWidth, format: formatWidth, center: true, optional: true });
    pan.append(this.pan, this.width);

    // DIRECT OUT: where it is patched, and its switch.
    const direct = card("DIRECT OUT", "in-direct");
    const dorow = el("div", "in-row");
    this.patch = el("output", "in-patch");
    this.patch.title = "The output the direct out is patched to, set in the console's Patchbay";
    const doOn = this.toggle(button("in-on", "ON", "Switch the direct out on or off"), () => this.id("direct.on"));
    dorow.append(this.patch, doOn);
    direct.append(dorow);

    // BUS ASSIGN: main L-R and C/MONO, the eight groups, STEREO PAN.
    const bus = card("BUS ASSIGN", "in-bus");
    const mains = el("div", "in-row");
    mains.append(
      this.toggle(button("in-bus-btn main", "L-R", "Assign to the main L-R"), () => this.id("bus.lr")),
      this.toggle(button("in-bus-btn main", "C/MONO", "Assign to the main centre or mono"), () => this.id("bus.cmono")),
    );
    const groups = el("div", "in-groups");
    groups.setAttribute("role", "group");
    groups.setAttribute("aria-label", "Groups");
    this.groupNames = [];
    for (let g = 1; g <= 8; g++) {
      const b = this.toggle(button("in-bus-btn grp"), () => this.id("bus." + g));
      const name = el("span", "gname");
      b.append(el("span", "gnum", String(g)), name);
      this.groupNames.push(name);
      groups.append(b);
    }
    const stereo = this.toggle(button("in-bus-btn stereo", "STEREO PAN", "Groups follow the channel's pan in pairs"), () => this.id("bus.stereo"));
    bus.append(mains, groups, stereo);

    // COLOR: kept in this browser only (spec 47).
    const color = card("COLOR", "in-color");
    this.swatches = el("div", "swatches");
    this.swatches.setAttribute("role", "radiogroup");
    this.swatches.setAttribute("aria-label", "Channel color");
    for (const c of PALETTE) {
      const b = button("swatch", "", c);
      b.setAttribute("role", "radio");
      b.setAttribute("aria-label", c);
      b.dataset.color = c;
      b.style.setProperty("--swatch", c);
      b.onclick = () => this.channel() && pickTint(this.channel(), c);
      this.swatches.append(b);
    }
    this.noTint = button("no-tint", "NONE", "No color");
    this.noTint.onclick = () => this.channel() && pickTint(this.channel(), null);
    const crow = el("div", "in-row");
    crow.append(this.noTint, el("p", "in-note", "Kept in this browser only; the console does not show it."));
    color.append(this.swatches, crow);
    onTint(() => this.render());

    this.unread = el("p", "in-unread", "The console's input section is not read yet: these controls work in the demo only.");
    root.append(this.unread, pre, bus, delay, direct, pan, color);
  }

  // toggle wires a button to a true/false control. With hold, it
  // switches only after being held for holdMs, so a stray touch cannot
  // switch phantom power on a live microphone.
  //
  // An optional control is hidden, not disabled, on a channel the
  // console has read that does not have it.
  toggle(b, idOf, { hold = false, optional = false, momentary = false } = {}) {
    const store = this.store;
    const flip = () => {
      const id = idOf();
      if (id) store.tap(id, momentary || store.value(id) !== true);
    };
    if (!hold) b.onclick = flip;
    else {
      let timer = 0;
      const cancel = () => {
        clearTimeout(timer);
        timer = 0;
        b.classList.remove("holding");
      };
      b.addEventListener("pointerdown", (e) => {
        if (e.button > 0 || b.disabled) return;
        e.preventDefault();
        b.classList.add("holding");
        this.holdNote.textContent = "Keep holding to switch 48V…";
        timer = setTimeout(() => {
          cancel();
          this.holdNote.textContent = "";
          flip();
        }, holdMs);
      });
      for (const ev of ["pointerup", "pointerleave", "pointercancel"])
        b.addEventListener(ev, () => {
          if (timer) this.holdNote.textContent = "Hold 48V for a moment to switch it.";
          cancel();
        });
    }
    b.idOf = idOf;
    b.optional = optional;
    this.toggles.push(b);
    return b;
  }

  // slider makes a horizontal slider with a readout. A drag moves the
  // value by the finger's travel; a double tap sets reset, if given.
  slider(label, idOf, { toPos, fromPos, format, reset, drag, center = false, optional = false }) {
    const store = this.store;
    const s = el("div", "in-slider" + (center ? " center" : ""));
    s.setAttribute("role", "slider");
    if (label) s.setAttribute("aria-label", label);
    const track = el("div", "in-track");
    track.append(el("div", "in-fill"), el("div", "in-thumb"));
    const out = el("output", "in-value");
    if (label) s.append(el("span", "in-label", label));
    s.append(track, out);
    s.idOf = idOf;
    s.toPos = toPos;
    s.format = format;
    s.out = out;
    s.optional = optional;
    let d = null;
    let lastTap = 0;
    const end = (e) => {
      if (!d || e.pointerId !== d.pointer) return;
      const id = d.id;
      d = null;
      store.release(id);
    };
    s.addEventListener("pointerdown", (e) => {
      if (e.button > 0 || d) return;
      e.preventDefault();
      const id = idOf();
      if (!id) return;
      if (reset !== undefined && e.timeStamp - lastTap < doubleTapMs) {
        lastTap = 0;
        store.tap(id, reset);
        return;
      }
      lastTap = e.timeStamp;
      if (!store.grab(id)) return;
      s.setPointerCapture(e.pointerId);
      d = { id, pointer: e.pointerId, x: e.clientX, start: store.value(id), travel: track.clientWidth };
    });
    s.addEventListener("pointermove", (e) => {
      if (!d || e.pointerId !== d.pointer) return;
      const dx = e.clientX - d.x;
      const fine = this.fine();
      store.move(d.id, drag ? drag(d.start, dx, d.travel, fine) : dragByPos(d.start, dx, d.travel, toPos, fromPos, fine));
    });
    s.addEventListener("pointerup", end);
    s.addEventListener("pointercancel", end);
    s.addEventListener("lostpointercapture", end);
    this.sliders.push(s);
    return s;
  }

  render() {
    const store = this.store;
    const ch = this.channel();
    const read = ch !== "" && store.has(this.id("input.gain")); // the channel's input section is known
    const stereo = store.value(this.id("input.stereo")) === true;
    // A mic input is one with 48V: an analog stage input.
    this.range = !read || store.has(this.id("input.phantom")) ? MIC_GAIN : LINE_GAIN;
    this.phase.title = stereo ? "Polarity: invert the left side only (a stereo channel)" : "Polarity: invert the signal";
    for (const b of this.toggles) {
      const id = b.idOf();
      const has = id !== "" && store.has(id);
      b.hidden = b.optional && read && !has;
      b.disabled = !has || !store.canWrite(id);
      b.setAttribute("aria-pressed", String(has && store.value(id) === true));
      b.classList.toggle("pending", has && store.pending(id));
    }
    for (const s of this.sliders) {
      const id = s.idOf();
      const has = id !== "" && store.has(id);
      const v = store.value(id);
      // WIDTH is not read from the console: a stereo channel still shows it, empty.
      s.hidden = s.optional && !has && !(s === this.width && stereo);
      s.classList.toggle("none", !has);
      s.classList.toggle("off", has && !store.canWrite(id));
      s.classList.toggle("held", has && store.held(id));
      s.style.setProperty("--pos", String(has ? s.toPos(v) : 0));
      s.out.textContent = has ? s.format(v) : "—";
      s.setAttribute("aria-valuetext", has ? s.format(v) : "");
    }
    const patch = ch ? store.value(this.id("direct.patch")) : undefined;
    this.patch.textContent = typeof patch === "string" && patch ? patch : "—";
    this.patch.title = patch
      ? "The output the direct out is patched to, set in the console's Patchbay"
      : ch && store.has(this.id("direct.patch")) ? "Not patched: patch it in the console's Patchbay" : "Not read from the console: see its Patchbay";
    this.groupNames.forEach((n, i) => {
      const name = store.value(`group.${i + 1}.name`);
      n.textContent = typeof name === "string" ? name : "";
    });
    this.unread.hidden = !ch || read;
    const src = ch ? store.value(this.id("input.source")) : undefined;
    this.source.textContent = typeof src === "string" && src ? src : "—";
    this.stereoTag.hidden = !stereo;
    this.panTitle.textContent = stereo ? "BAL / WIDTH" : "PAN";
    this.pan.querySelector(".in-label").textContent = stereo ? "BAL" : "";
    const tint = ch ? tintOf(ch) : "";
    for (const b of this.swatches.children) b.setAttribute("aria-checked", String(b.dataset.color === tint));
    this.noTint.setAttribute("aria-pressed", String(!tint));
  }
}
