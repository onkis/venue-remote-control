// What the UI knows about each control, and what it has asked for.
//
// A control shows the user's own value while they hold it and until the
// server answers their last request; otherwise it shows the server's.
// That is the client half of the echo rule (spec 26): the console's
// read-back never fights a finger, and a slow console never makes a
// fader jump back after release.

const giveUpMs = 10000; // stop waiting for an answer after this long

export class ControlStore {
  // send(message) -> bool sends a "set" and reports whether it went.
  // The timer functions are wrapped, not passed bare: a browser refuses
  // setTimeout called as a method of another object.
  // interval is the least time between sends for a held control: a
  // number of milliseconds, or a function from a control id to one.
  constructor({ send, interval = 100, now = () => performance.now(), setTimer = (fn, ms) => setTimeout(fn, ms), clearTimer = (t) => clearTimeout(t) }) {
    this.send = send;
    this.interval = typeof interval === "function" ? interval : () => interval;
    this.now = now;
    this.setTimer = setTimer;
    this.clearTimer = clearTimer;
    this.controls = new Map();
    this.seq = 0;
    this.readOnly = false;
    this.writable = null; // strip groups that can be changed; null means all
    this.onchange = () => {}; // (id) a control's shown value or pending state changed
    this.onerror = () => {}; // (id, message) the server refused a change
  }

  nextSeq() {
    return ++this.seq;
  }

  entry(id) {
    let c = this.controls.get(id);
    if (!c) {
      c = { server: undefined, approx: false, local: undefined, held: false, waiting: 0, sentAt: 0, dirty: false, lastSend: -Infinity, timer: null };
      this.controls.set(id, c);
    }
    return c;
  }

  has(id) {
    return this.controls.get(id)?.server !== undefined;
  }

  ids() {
    return [...this.controls.keys()].filter((id) => this.has(id));
  }

  // load takes the controls of a "state" message. Controls it does not
  // mention are forgotten, unless the user is in the middle of changing
  // them.
  load(controls) {
    for (const [id, c] of this.controls) {
      if (!(id in controls) && !c.held && !c.waiting) {
        this.controls.delete(id);
        this.onchange(id);
      }
    }
    for (const c of Object.values(controls)) this.change(c);
  }

  // change takes one control from a "state" or "change" message.
  change({ id, value, approx = false, from = "" }) {
    const c = this.entry(id);
    if (c.server === value && c.approx === approx && c.from === from) return;
    c.server = value;
    c.approx = approx;
    c.from = from;
    this.onchange(id);
  }

  // reply takes an "ack" or "error". Only the answer to the newest
  // request for a control counts; answers to older ones are ignored.
  reply(m) {
    const c = this.controls.get(m.id);
    if (!c || !c.waiting || m.seq !== c.waiting) return false;
    c.waiting = 0;
    this.rtt = { seq: m.seq, ms: Math.round(this.now() - c.sentAt) };
    if (m.type === "ack" && !m.superseded) {
      c.server = m.value;
      c.approx = false; // it was written exactly
    }
    this.onchange(m.id);
    if (m.type === "error") this.onerror(m.id, m.message);
    return true;
  }

  // disconnected forgets requests that can no longer be answered.
  disconnected() {
    for (const [id, c] of this.controls) {
      this.clearTimer(c.timer);
      c.timer = null;
      if (c.waiting) {
        c.waiting = 0;
        this.onchange(id);
      }
    }
  }

  // pending reports whether the user's value is still on its way.
  pending(id) {
    const c = this.controls.get(id);
    if (!c || !c.waiting) return false;
    if (this.now() - c.sentAt > giveUpMs) {
      c.waiting = 0;
      return false;
    }
    return true;
  }

  // value is what the control should show.
  value(id) {
    const c = this.controls.get(id);
    if (!c) return undefined;
    return c.held || this.pending(id) ? c.local : c.server;
  }

  // approx reports whether the shown value is the server's coarse reading.
  approx(id) {
    const c = this.controls.get(id);
    return !!c && c.approx && !c.held && !this.pending(id);
  }

  // unconfirmed reports whether the value was kept from an earlier run
  // and has not been read from the console in this one.
  unconfirmed(id) {
    return this.controls.get(id)?.from === "cache";
  }

  // canWrite reports whether the server will take a change to id.
  canWrite(id) {
    return this.has(id) && this.canSend(id);
  }

  // canSend reports whether the server would take a change to id, read
  // or not.
  canSend(id) {
    if (this.readOnly) return false;
    const group = id.split(".")[0];
    // "console.selected" is the console's own, not a strip group's.
    return !this.writable || group === "console" || this.writable.includes(group);
  }

  held(id) {
    return !!this.controls.get(id)?.held;
  }

  // grab starts a held change, as a finger landing on a fader.
  grab(id) {
    if (!this.canWrite(id)) return false;
    const c = this.entry(id);
    c.local = this.value(id);
    c.held = true;
    c.dirty = false;
    this.onchange(id);
    return true;
  }

  // move sets the held value. It is sent at once if nothing was sent
  // for interval, otherwise when the interval is up; values in between
  // are skipped.
  move(id, value) {
    const c = this.controls.get(id);
    if (!c || !c.held || c.local === value) return;
    c.local = value;
    if (!c.dirty) c.dirtyAt = this.now(); // the oldest move not yet sent
    c.dirty = true; // not yet sent
    this.onchange(id);
    const wait = c.lastSend + this.interval(id) - this.now();
    if (wait <= 0) this.sendNow(id, c);
    else if (c.timer === null) {
      c.timer = this.setTimer(() => {
        c.timer = null;
        if (c.held) this.sendNow(id, c);
      }, wait);
    }
  }

  // release ends a held change, sending the final value if the last
  // send was not it.
  release(id) {
    const c = this.controls.get(id);
    if (!c || !c.held) return;
    this.clearTimer(c.timer);
    c.timer = null;
    if (c.dirty) this.sendNow(id, c);
    c.held = false;
    this.onchange(id);
  }

  // tap sets a value in one go, as for a mute button or a double-tap.
  // With unread it may be a control not read from the console yet, such
  // as the direct out level (spec 51): the set reads it.
  tap(id, value, { unread = false } = {}) {
    if (!(unread ? this.canSend(id) : this.canWrite(id))) return false;
    const c = this.entry(id);
    this.clearTimer(c.timer);
    c.timer = null;
    c.local = value;
    const sent = this.sendNow(id, c);
    this.onchange(id);
    return sent;
  }

  sendNow(id, c) {
    const seq = this.nextSeq();
    c.lastSend = this.now();
    // For the server's latency log: how long this change waited here,
    // and the round trip of the last answered set.
    const m = { type: "set", seq, id, value: c.local, wait_ms: c.dirty ? Math.round(c.lastSend - c.dirtyAt) : 0 };
    if (this.rtt) {
      m.rtt_seq = this.rtt.seq;
      m.rtt_ms = this.rtt.ms;
      this.rtt = null;
    }
    c.dirty = false;
    if (!this.send(m)) return false;
    c.waiting = seq;
    c.sentAt = c.lastSend;
    return true;
  }
}
