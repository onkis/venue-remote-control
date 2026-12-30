// Shared pieces of the CHANNEL view's sections (INPUT, COMP, GATE):
// switches and sliders bound to controls in the store.

import { FINE } from "./fader.js";

const holdMs = 600; // how long a hold-to-switch button must be held
const doubleTapMs = 320;

export const clamp = (v, lo, hi) => (v < lo ? lo : v > hi ? hi : v);

// dragByPos moves a value whose slider position is toPos(value) by
// pixels of a travel pixels long.
export function dragByPos(start, pixels, travel, toPos, fromPos, fine = false) {
  if (!(travel > 0)) return start;
  return fromPos(toPos(start) + pixels / travel / (fine ? FINE : 1));
}

export function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

export function button(cls, text, title) {
  const b = el("button", cls, text);
  b.type = "button";
  if (title) b.title = title;
  return b;
}

export function card(title, cls) {
  const c = el("section", "in-card " + (cls ?? ""));
  c.append(el("h3", "", title));
  return c;
}

// Panel holds a section's switches and sliders and draws them from the
// store. id(part) is a control of the selected channel ("" for none);
// channel() is the selected channel's strip id; fine() is FINE.
export class Panel {
  constructor(store, { id, channel, fine }) {
    this.store = store;
    this.id = id;
    this.channel = channel;
    this.fine = fine;
    this.toggles = [];
    this.sliders = [];
    this.holdNote = el("p", "in-note", "");
  }

  // toggle wires a button to a true/false control. With hold, it
  // switches only after being held for holdMs, so a stray touch cannot
  // switch phantom power on a live microphone. A momentary button
  // always sends true (a one-shot such as GUESS).
  //
  // An optional control is hidden, not disabled, on a channel the
  // console has read that does not have it.
  toggle(b, idOf, { hold = false, optional = false, momentary = false, holdName = "48V" } = {}) {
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
        this.holdNote.textContent = `Keep holding to switch ${holdName}…`;
        timer = setTimeout(() => {
          cancel();
          this.holdNote.textContent = "";
          flip();
        }, holdMs);
      });
      for (const ev of ["pointerup", "pointerleave", "pointercancel"])
        b.addEventListener(ev, () => {
          if (timer) this.holdNote.textContent = `Hold ${holdName} for a moment to switch it.`;
          cancel();
        });
    }
    b.idOf = idOf;
    b.optional = optional;
    this.toggles.push(b);
    return b;
  }

  // slider makes a slider with a readout, horizontal or vertical. A drag
  // moves the value by the finger's travel; a double tap sets reset, if
  // given.
  slider(label, idOf, { toPos, fromPos, format, reset, drag, center = false, optional = false, vertical = false }) {
    const store = this.store;
    const s = el("div", "in-slider" + (center ? " center" : "") + (vertical ? " vertical" : ""));
    s.setAttribute("role", "slider");
    if (label) s.setAttribute("aria-label", label);
    if (vertical) s.setAttribute("aria-orientation", "vertical");
    const track = el("div", "in-track");
    track.append(el("div", "in-fill"), el("div", "in-thumb"));
    const out = el("output", "in-value");
    if (vertical) s.append(track, out, el("span", "in-label", label));
    else {
      if (label) s.append(el("span", "in-label", label));
      s.append(track, out);
    }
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
      d = { id, pointer: e.pointerId, x: e.clientX, y: e.clientY, start: store.value(id), travel: vertical ? track.clientHeight : track.clientWidth };
    });
    s.addEventListener("pointermove", (e) => {
      if (!d || e.pointerId !== d.pointer) return;
      const dx = vertical ? d.y - e.clientY : e.clientX - d.x; // up is more
      const fine = this.fine();
      store.move(d.id, drag ? drag(d.start, dx, d.travel, fine) : dragByPos(d.start, dx, d.travel, toPos, fromPos, fine));
    });
    s.addEventListener("pointerup", end);
    s.addEventListener("pointercancel", end);
    s.addEventListener("lostpointercapture", end);
    this.sliders.push(s);
    return s;
  }

  // renderControls draws every switch and slider from the store. read
  // says the console has shown this section for the selected channel:
  // an optional control it does not have is then hidden.
  renderControls(read, keepSlider = () => false) {
    const store = this.store;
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
      s.hidden = s.optional && !has && !keepSlider(s);
      s.classList.toggle("none", !has);
      s.classList.toggle("off", has && !store.canWrite(id));
      s.classList.toggle("held", has && store.held(id));
      s.style.setProperty("--pos", String(has ? s.toPos(v) : 0));
      s.out.textContent = has ? s.format(v) : "—";
      s.setAttribute("aria-valuetext", has ? s.format(v) : "");
    }
  }
}
