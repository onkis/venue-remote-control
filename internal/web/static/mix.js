// The MIX view: a scrolling bay of channel strips and a pinned master.
// Strips are DOM; each strip's meter is a small canvas.

import { groupStrips, drawMeter, readColors } from "./meters.js";
import { loadBank, saveBank, pick } from "./userbank.js";
import { tintOf, textOn, onTint } from "./tint.js";
import { MARKS, OFF, posToDb, dbToPos, formatDb, formatMark, dragPos, dragPan, formatPan } from "./fader.js";

const kindOrder = ["in", "fx", "aux", "pq", "matrix", "group", "vca"];
// Which strips each console page carries.
const pageKinds = { inputs: ["in", "fx"], outputs: ["aux", "pq", "matrix", "group", "vca"] };
const kindTag = { in: "", fx: "FX", aux: "AUX", pq: "PQ", matrix: "MTX", group: "GRP", vca: "VCA" };
const doubleTapMs = 320;

function el(tag, cls, text) {
  const e = document.createElement(tag);
  if (cls) e.className = cls;
  if (text !== undefined) e.textContent = text;
  return e;
}

// stripOf splits a control id: "in.6.fader" -> ["in.6", "fader"].
export function stripOf(id) {
  const dot = id.lastIndexOf(".");
  return [id.slice(0, dot), id.slice(dot + 1)];
}

// sortStrips orders strip ids by kind, then number.
export function sortStrips(ids) {
  const key = (id) => {
    const [kind, num] = id.split(".");
    return [kindOrder.indexOf(kind), Number(num) || 0];
  };
  return ids
    .filter((id) => kindOrder.includes(id.split(".")[0]))
    .sort((a, b) => {
      const [ka, na] = key(a);
      const [kb, nb] = key(b);
      return ka - kb || na - nb;
    });
}

// sendOf splits a send control id: "in.6.send.3.level" ->
// { strip: "in.6", aux: 3, part: "level" }, or null for any other id.
export function sendOf(id) {
  const m = /^(in\.\d+)\.send\.(\d+)\.(level|on|pre)$/.exec(id);
  return m ? { strip: m[1], aux: Number(m[2]), part: m[3] } : null;
}

// In AUX SENDS a channel strip's fader, MUTE and SOLO stand for the
// send's level, ON and PRE.
const sendPart = { fader: "level", mute: "on", solo: "pre" };
const partParam = { level: "fader", on: "mute", pre: "solo" };

export class MixView {
  // only, if given, limits the bay to the one strip it returns ("" for
  // none), whatever the page: the CHANNEL view's strip (spec 42).
  constructor(root, store, levels, { only = null } = {}) {
    this.only = only;
    this.root = root;
    this.bay = root.querySelector(".bay");
    this.picker = root.querySelector(".aux-picker");
    this.masterBox = root.querySelector(".master");
    this.store = store;
    this.levels = levels;
    this.fine = false;
    this.page = ""; // the console page; "" shows every strip
    this.jump = ""; // a strip kind the bay still has to scroll to
    this.aux = 0; // AUX SENDS: the aux whose sends the faders show; 0 is the plain mix
    this.user = { on: false, ids: [] }; // the page's USER bank (spec 40)
    this.strips = new Map(); // strip id -> parts
    this.order = [];
    this.groups = [];
    this.raf = 0;
    this.last = 0;
    this.queued = false;
    this.colors = readColors();
    this.tick = this.tick.bind(this);
    new ResizeObserver(() => this.sizeMeters()).observe(root);
    document.fonts?.ready.then(() => (this.colors = readColors()));
    onTint((id) => {
      const parts = this.strips.get(id);
      if (parts) this.applyTint(parts);
    });
  }

  // applyTint gives a strip the colour the operator chose for it on
  // this device, or takes it away (spec 47).
  applyTint(parts) {
    const c = tintOf(parts.strip);
    parts.el.classList.toggle("tinted", !!c);
    if (c) {
      parts.el.style.setProperty("--tint", c);
      parts.el.style.setProperty("--tint-text", textOn(c));
    } else {
      parts.el.style.removeProperty("--tint");
      parts.el.style.removeProperty("--tint-text");
    }
  }

  setFine(on) {
    this.fine = on;
  }

  // setPage shows only the strips of the console's page: the console
  // reads and changes one page at a time, so the others would be stale.
  setPage(page) {
    if (!(page in pageKinds)) page = "";
    if (page === this.page) return;
    this.page = page;
    this.user = page ? loadBank(page) : { on: false, ids: [] };
    // The Outputs page opens at the VCAs, the strips used most there.
    this.jump = page === "outputs" ? "vca" : "";
    this.bay.scrollLeft = 0;
    this.rebuild();
    this.applyJump();
  }

  // applyJump scrolls the bay to the first strip of the kind setPage
  // asked for, once that strip exists and the view is on screen.
  applyJump() {
    if (this.userOn()) this.jump = ""; // the USER bank is shown whole
    if (!this.jump || this.aux || this.root.hidden) return;
    const first = this.order.find((id) => id.startsWith(this.jump + "."));
    const parts = first && this.strips.get(first);
    if (!parts || !parts.el.offsetWidth) return;
    this.jump = "";
    this.bay.scrollLeft = parts.el.offsetLeft - this.bay.offsetLeft;
  }

  // setAux switches between the mix (0) and sends on faders for one aux.
  setAux(aux) {
    if (aux === this.aux) return;
    this.aux = aux;
    this.root.classList.toggle("sends", aux > 0);
    this.key = "";
    this.rebuild();
    this.renderPicker();
  }

  // auxes lists the auxes known, by number: from the aux strips (read
  // on the console's Outputs page, or named in an earlier run) and from
  // the sends read so far. Before any is known it is all sixteen.
  auxes() {
    const seen = new Set();
    for (const id of this.store.ids()) {
      const m = /^aux\.(\d+)\.(fader|name)$/.exec(id) ?? /^in\.\d+\.send\.(\d+)\.level$/.exec(id);
      if (m) seen.add(Number(m[1]));
    }
    if (!seen.size) return Array.from({ length: 16 }, (_, i) => i + 1);
    return [...seen].sort((a, b) => a - b);
  }

  // renderPicker draws the row of aux buttons shown in AUX SENDS.
  renderPicker() {
    if (!this.picker) return;
    this.picker.hidden = !this.aux;
    this.picker.textContent = "";
    if (!this.aux) return;
    for (const n of this.auxes()) {
      const b = el("button");
      b.type = "button";
      b.append(el("span", "num", String(n)), el("span", "name", this.store.value(`aux.${n}.name`) ?? ""));
      b.setAttribute("aria-pressed", String(n === this.aux));
      b.onclick = () => {
        this.setAux(n);
        this.onaux?.(n);
      };
      this.picker.append(b);
    }
  }

  // cid is the control behind one part of a strip in the current mode,
  // or "" if the strip has no such part now.
  cid(strip, param) {
    if (this.aux && strip.startsWith("in.")) {
      if (param === "name") return strip + ".name";
      return sendPart[param] ? `${strip}.send.${this.aux}.${sendPart[param]}` : "";
    }
    return strip + "." + param;
  }

  // lockChanged marks the strips the server will not change.
  lockChanged() {
    for (const [strip, parts] of this.strips) parts.el.classList.toggle("locked", !this.canWrite(strip));
  }

  canWrite(strip) {
    const s = this.store;
    return !s.readOnly && (!s.writable || s.writable.includes(strip.split(".")[0]));
  }

  // controlChanged is called for every control whose shown value or
  // pending state changed.
  controlChanged(id) {
    const send = sendOf(id);
    if (send) {
      const parts = this.aux === send.aux && this.strips.get(send.strip);
      if (parts) this.render(parts, partParam[send.part]);
      return;
    }
    const [strip, param] = stripOf(id);
    if (this.aux && strip.startsWith("aux.") && (param === "name" || param === "fader")) this.renderPicker();
    const parts = this.strips.get(strip);
    if (param === "fader" && (!parts || !this.store.has(id))) {
      this.queueRebuild(); // a strip appeared or went
      return;
    }
    if (parts && (param === "name" || this.cid(strip, param) === id)) this.render(parts, param);
  }

  queueRebuild() {
    if (this.queued) return;
    this.queued = true;
    queueMicrotask(() => {
      this.queued = false;
      this.rebuild();
    });
  }

  // rebuild makes the strips match the controls the store knows.
  rebuild() {
    const have = this.store.ids().filter((id) => id.endsWith(".fader")).map((id) => stripOf(id)[0]);
    // AUX SENDS shows the input channels, whatever page the console is on.
    const shown = this.only ? null : this.aux ? ["in"] : pageKinds[this.page];
    const one = this.only?.();
    const full = sortStrips(have).filter((id) => (this.only ? id === one : !shown || shown.includes(id.split(".")[0])));
    // The USER bank shows its strips alone; the drawer still lists
    // every bank of the page.
    const user = this.userOn();
    const order = user ? pick(full, this.user.ids) : full;
    // The pinned strip: in AUX SENDS the aux's master. The mix has
    // none: the main fader is not shown (Mike, 10 Dec 2026).
    const pinned = "aux." + this.aux;
    const master = this.aux > 0 && have.includes(pinned);
    const key = this.aux + "|" + order.join() + "|" + master + "|" + user + "|" + full.join();
    if (key === this.key) return;
    this.key = key;
    this.order = order;
    this.groups = groupStrips(full);

    const starts = new Set(user ? [] : this.groups.map((g) => g.strips[0].id));
    const old = this.strips;
    this.strips = new Map();
    this.bay.textContent = "";
    for (const id of order) {
      const parts = old.get(id) ?? this.makeStrip(id, [id]);
      parts.el.classList.toggle("bank-start", starts.has(id));
      this.strips.set(id, parts);
      this.bay.append(parts.el);
    }
    this.masterBox.textContent = "";
    this.masterBox.hidden = !master;
    if (master) {
      const parts = this.makeStrip(pinned, [pinned]);
      parts.pinned = true; // outside the bay: always on screen
      this.strips.set(pinned, parts);
      this.masterBox.append(parts.el);
    }
    for (const parts of this.strips.values()) {
      const send = this.aux > 0 && parts.strip.startsWith("in.");
      parts.mute.textContent = send ? "ON" : "MUTE";
      parts.solo.textContent = send ? "PRE" : "SOLO";
      for (const p of ["fader", "mute", "solo", "pan", "name"]) this.render(parts, p);
      this.applyTint(parts);
    }
    this.sizeMeters();
    this.renderPicker();
    this.applyJump();
    this.onbanks?.();
  }

  makeStrip(strip, meterIds) {
    const [kind, num] = strip.split(".");
    const store = this.store;
    const root = el("div", "strip kind-" + kind);
    root.dataset.strip = strip;
    root.classList.toggle("locked", !this.canWrite(strip));
    const parts = { strip, el: root, meterIds, lastTap: 0, lastX: 0, lastY: 0 };

    parts.db = el("output", "db");
    parts.db.setAttribute("aria-label", "Level");
    root.append(parts.db);

    // Pan: a centre-zero slider.
    parts.pan = el("div", "pan");
    parts.pan.setAttribute("role", "slider");
    parts.pan.setAttribute("aria-label", "Pan");
    parts.pan.setAttribute("aria-valuemin", "-100");
    parts.pan.setAttribute("aria-valuemax", "100");
    parts.panFill = el("div", "pan-fill");
    parts.panThumb = el("div", "pan-thumb");
    parts.pan.append(parts.panFill, parts.panThumb);
    root.append(parts.pan);
    this.slider(parts.pan, () => this.cid(strip, "pan"), parts, {
      start: () => store.value(strip + ".pan") ?? 0,
      travel: () => parts.pan.clientWidth - 12,
      to: (start, dx, dy, travel) => dragPan(start, dx, travel, this.fine),
      reset: 0,
    });

    for (const [param, label] of [["mute", "MUTE"], ["solo", "SOLO"]]) {
      const b = el("button", param, label);
      b.type = "button";
      b.onclick = () => {
        const id = this.cid(strip, param);
        store.tap(id, !store.value(id));
      };
      parts[param] = b;
      root.append(b);
    }

    const row = el("div", "fader-row");
    const scale = el("div", "scale");
    for (const db of MARKS) {
      const m = el("span", db === 0 ? "zero" : "", formatMark(db));
      m.style.setProperty("--at", String(dbToPos(db === OFF ? -1000 : db)));
      scale.append(m);
    }
    parts.fader = el("div", "fader");
    parts.fader.setAttribute("role", "slider");
    parts.fader.setAttribute("aria-label", "Fader");
    parts.fader.setAttribute("aria-orientation", "vertical");
    parts.fader.append(el("div", "slot"), el("div", "cap"));
    this.slider(parts.fader, () => this.cid(strip, "fader"), parts, {
      start: () => dbToPos(store.value(this.cid(strip, "fader"))),
      travel: () => parts.fader.clientHeight - parts.fader.querySelector(".cap").offsetHeight,
      to: (start, dx, dy, travel) => posToDb(dragPos(start, -dy, travel, this.fine)),
      reset: 0,
    });
    parts.canvas = el("canvas", "meter");
    parts.canvas.style.setProperty("--bars", String(Math.max(1, meterIds.length)));
    parts.ctx = parts.canvas.getContext("2d");
    row.append(scale, parts.fader, parts.canvas);
    root.append(row);

    const scribble = el("div", "scribble");
    const tag = strip === "main" ? "MAIN" : (kindTag[kind] ? kindTag[kind] + " " : "") + (kind === "in" ? String(num).padStart(2, "0") : num);
    parts.num = el("span", "num", tag);
    parts.name = el("span", "name");
    scribble.append(parts.num, parts.name);
    // Tapping an input channel's name opens it in the CHANNEL view.
    if (kind === "in" && !this.only) {
      scribble.classList.add("tap");
      scribble.onclick = () => this.onscribble?.(strip);
    }
    root.append(scribble);
    return parts;
  }

  // slider wires pointer dragging for a fader or a pan control. Each
  // control captures its own pointer, so several can move at once.
  // A drag moves the value by the finger's travel from where it was;
  // the control does not jump to the finger.
  slider(target, idOf, parts, { start, travel, to, reset }) {
    const store = this.store;
    let drag = null;
    const end = (e) => {
      if (!drag || e.pointerId !== drag.pointer) return;
      const id = drag.id;
      drag = null;
      store.release(id);
    };
    target.addEventListener("pointerdown", (e) => {
      if (e.button > 0 || drag) return;
      e.preventDefault();
      const id = idOf(); // the control this part stands for now
      if (!id) return;
      // A second tap close to the first resets the control.
      if (e.timeStamp - parts.lastTap < doubleTapMs && parts.lastTarget === id && Math.hypot(e.clientX - parts.lastX, e.clientY - parts.lastY) < 30) {
        parts.lastTap = 0;
        store.tap(id, reset);
        return;
      }
      parts.lastTap = e.timeStamp;
      parts.lastTarget = id;
      parts.lastX = e.clientX;
      parts.lastY = e.clientY;
      if (!store.grab(id)) return;
      target.setPointerCapture(e.pointerId);
      drag = { id, pointer: e.pointerId, x: e.clientX, y: e.clientY, start: start(), travel: travel() };
    });
    target.addEventListener("pointermove", (e) => {
      if (!drag || e.pointerId !== drag.pointer) return;
      store.move(drag.id, to(drag.start, e.clientX - drag.x, e.clientY - drag.y, drag.travel));
    });
    target.addEventListener("pointerup", end);
    target.addEventListener("pointercancel", end);
    target.addEventListener("lostpointercapture", end);
  }

  // render updates one part of a strip from the store.
  render(parts, param) {
    const store = this.store;
    const id = this.cid(parts.strip, param);
    const has = id !== "" && store.has(id);
    const v = store.value(id);
    switch (param) {
      case "fader":
        parts.fader.hidden = !has;
        parts.fader.style.setProperty("--pos", String(has ? dbToPos(v) : 0));
        parts.fader.classList.toggle("held", store.held(id));
        parts.fader.setAttribute("aria-valuetext", has ? formatDb(v) + " dB" : "");
        parts.db.textContent = has ? formatDb(v, store.approx(id)) : "";
        parts.db.title = !has || !store.approx(id) ? "" : sendOf(id) ? "Read from the ring of lights round the console's knob: within a few dB" : "Read from the console's small on-screen fader: close, not exact";
        // A send from the last run, not yet read again from the console.
        parts.db.classList.toggle("unconfirmed", has && store.unconfirmed(id));
        break;
      case "mute":
      case "solo":
        parts[param].hidden = !has;
        parts[param].setAttribute("aria-pressed", String(v === true));
        parts[param].classList.toggle("pending", store.pending(id));
        break;
      case "pan": {
        parts.pan.classList.toggle("none", !has);
        const pan = has ? v : 0;
        parts.pan.style.setProperty("--pan", String(pan / 100));
        parts.pan.setAttribute("aria-valuenow", String(pan));
        parts.pan.setAttribute("aria-valuetext", formatPan(pan));
        parts.pan.title = has ? "Pan " + formatPan(pan) : "";
        parts.pan.classList.toggle("held", store.held(id));
        break;
      }
      case "name":
        parts.name.textContent = has ? v : "";
        // A name from the last run, not yet read again from the console.
        parts.name.classList.toggle("unconfirmed", has && store.unconfirmed(id));
        parts.name.title = has && store.unconfirmed(id) ? "From the last run; not yet read from the console" : "";
        break;
    }
    const waiting = ["fader", "pan", "mute", "solo"].some((p) => {
      const c = this.cid(parts.strip, p);
      return c !== "" && store.pending(c);
    });
    parts.el.classList.toggle("pending", waiting);
  }

  // banks lists the bay's banks for the drawer.
  banks() {
    return this.groups.map(({ key, kind, label }) => ({ key, kind, label, pressed: false }));
  }

  // userOn says whether the bay shows the USER bank: in the mix only,
  // and only on a page that has one.
  userOn() {
    return this.user.on && !this.aux && this.page !== "";
  }

  // userBank describes the page's USER bank for the drawer and the
  // picker, or is null where there is none (AUX SENDS, an unknown page).
  userBank() {
    if (this.aux || this.page === "") return null;
    const groups = this.groups.map(({ key, kind, label, strips }) => ({
      key,
      kind,
      label,
      strips: strips.map((s) => {
        const name = this.store.value(s.id + ".name");
        return { id: s.id, label: s.label, name: typeof name === "string" ? name : "" };
      }),
    }));
    return { page: this.page, on: this.user.on, ids: this.user.ids, groups };
  }

  // setUser shows the USER bank alone, or the whole page again.
  setUser(on) {
    this.setUserBank({ on: !!on, ids: this.user.ids });
  }

  // setUserIds changes the strips in the USER bank. An emptied bank is
  // switched off: it would show an empty bay.
  setUserIds(ids) {
    this.setUserBank({ on: this.user.on && ids.length > 0, ids });
  }

  setUserBank(bank) {
    if (this.page === "") return;
    const was = this.userOn();
    this.user = bank;
    saveBank(this.page, bank);
    if (this.userOn() !== was) this.bay.scrollLeft = 0;
    this.rebuild();
    this.onbanks?.();
  }

  // selectBank scrolls the bay to a bank. It leaves the USER bank first.
  selectBank(key) {
    if (this.userOn()) this.setUser(false);
    const g = this.groups.find((x) => x.key === key);
    const first = g && this.strips.get(g.strips[0].id);
    if (first) this.bay.scrollTo({ left: first.el.offsetLeft - this.bay.offsetLeft, behavior: "smooth" });
  }

  sizeMeters() {
    const dpr = window.devicePixelRatio || 1;
    for (const parts of this.strips.values()) {
      const c = parts.canvas;
      const w = c.clientWidth;
      const h = c.clientHeight;
      if (!w || !h) continue;
      parts.w = w;
      parts.h = h;
      c.width = Math.round(w * dpr);
      c.height = Math.round(h * dpr);
      parts.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    }
    this.colors = readColors();
  }

  start() {
    if (!this.raf) {
      this.last = 0;
      this.sizeMeters();
      this.applyJump();
      this.raf = requestAnimationFrame(this.tick);
    }
  }

  stop() {
    cancelAnimationFrame(this.raf);
    this.raf = 0;
  }

  tick(now) {
    const dt = this.last ? Math.min(now - this.last, 100) : 0;
    this.last = now;
    // Only strips on screen are drawn.
    const left = this.bay.scrollLeft - 150;
    const right = this.bay.scrollLeft + this.bay.clientWidth + 150;
    for (const parts of this.strips.values()) {
      if (!parts.w || !parts.meterIds.length) continue;
      if (!parts.pinned) {
        const x = parts.el.offsetLeft - this.bay.offsetLeft;
        if (x > right || x + parts.el.offsetWidth < left) continue;
      }
      const ctx = parts.ctx;
      ctx.clearRect(0, 0, parts.w, parts.h);
      const n = parts.meterIds.length;
      const barW = Math.floor((parts.w - (n - 1) * 2) / n);
      parts.meterIds.forEach((id, i) => {
        const level = this.levels.step(id, now, dt);
        if (!level) return;
        const dim = this.levels.stale || !this.levels.live(id);
        ctx.globalAlpha = dim ? 0.4 : 1;
        ctx.fillStyle = level.clip ? this.colors.red : this.colors.off;
        ctx.fillRect(i * (barW + 2), 0, barW, 4);
        drawMeter(ctx, this.colors, i * (barW + 2), 7, barW, parts.h - 7, level, dim);
      });
    }
    this.raf = requestAnimationFrame(this.tick);
  }
}
