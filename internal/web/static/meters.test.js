// Unit tests for the pure functions in meters.js and ws.js. Open
// /test.html to run them in a browser; `go test ./internal/web` also
// runs them when node is installed.

import { ease, peakHold, litSegments, segmentZone, meterDb, groupStrips, layout, layoutDefaults } from "./meters.js";
import { nextDelay, silentTooLong, idleLimit } from "./ws.js";
import { OFF, MARKS, posToDb, dbToPos, formatDb, formatMark, dragPos, dragPan, formatPan } from "./fader.js";
import { ControlStore } from "./controls.js";
import { sortStrips, stripOf, sendOf } from "./mix.js";
import { loadBank, saveBank, pick, toggle } from "./userbank.js";
import { LINE_GAIN, gainToPos, posToGain, delayToPos, posToDelay, dragByPos, formatInputGain, formatDelay, offsetToPos, posToOffset, formatOffset, widthToPos, posToWidth, formatWidth, formatLevel, DIRECT_LEVELS, formatStep } from "./input.js";
import { PALETTE, hslHex, textOn, loadTints, saveTints, setTint } from "./tint.js";
import { RANGES, step, sig3, logToPos, posToLog, linToPos, posToLin, formatDb as formatDynDb, formatMs, formatRatio, formatHz, compGR, gateGR, curve, mode } from "./dynamics.js";
import { freqToX, xToFreq, gainToY, yToGain, roundFreq, dragFreq, dragGain, dragQ, qToPos, posToQ, bandDb, curveDb, formatFreq, formatGain, formatQ } from "./eq.js";

function eq(got, want, what) {
  const g = JSON.stringify(got);
  const w = JSON.stringify(want);
  if (g !== w) throw new Error(`${what}: got ${g}, want ${w}`);
}

function near(got, want, tol, what) {
  if (!(Math.abs(got - want) <= tol)) throw new Error(`${what}: got ${got}, want ${want} ± ${tol}`);
}

function ok(cond, what) {
  if (!cond) throw new Error(what);
}

const range = (kind, from, to) => Array.from({ length: to - from + 1 }, (_, i) => `${kind}.${from + i}`);
const demoStrips = [...range("in", 1, 38), ...range("fx", 1, 8), ...range("aux", 1, 16), ...range("group", 1, 8), "main.l", "main.r"];

export const tests = [
  ["ease rises fast and falls slowly", () => {
    const up = ease(0, 1, 16);
    const down = 1 - ease(1, 0, 16);
    ok(up > 0.3, `one frame of attack only reached ${up}`);
    ok(down < 0.1, `one frame of release already fell ${down}`);
    ok(up > down * 3, "attack should be several times faster than release");
  }],
  ["ease never passes the target and settles on it", () => {
    let v = 0;
    for (let i = 0; i < 200; i++) {
      v = ease(v, 0.6, 16);
      ok(v <= 0.6, `overshot to ${v}`);
    }
    near(v, 0.6, 1e-6, "after 3 s");
    v = 1;
    for (let i = 0; i < 400; i++) {
      v = ease(v, 0.2, 16);
      ok(v >= 0.2, `undershot to ${v}`);
    }
    near(v, 0.2, 1e-6, "falling for 6 s");
    v = 1;
    for (let i = 0; i < 180; i++) v = ease(v, 0, 16);
    eq(v, 0, "a meter falling to silence reaches exactly 0 within 3 s");
    eq(litSegments(v, 100), 0, "and then lights nothing");
  }],
  ["ease gives the same result at any frame rate", () => {
    let a = 1;
    for (let i = 0; i < 12; i++) a = ease(a, 0, 1000 / 120); // 100 ms at 120 Hz
    let b = 1;
    for (let i = 0; i < 3; i++) b = ease(b, 0, 1000 / 30); // 100 ms at 30 Hz
    near(a, b, 1e-9, "120 Hz against 30 Hz");
    eq(ease(0.5, 1, 0), 0.5, "no time, no movement");
  }],
  ["peakHold holds the highest level, then falls to the input", () => {
    let s = peakHold(undefined, 0.8, 0);
    eq(s.value, 0.8, "start");
    s = peakHold(s, 0.2, 500);
    eq(s.value, 0.8, "held at 0.5 s");
    s = peakHold(s, 0.2, 1500);
    eq(s.value, 0.8, "still held at exactly the hold time");
    s = peakHold(s, 0.2, 2000);
    near(s.value, 0.8 - 0.7 * 0.5, 1e-9, "0.5 s into the fall");
    s = peakHold(s, 0.2, 2100);
    near(s.value, 0.8 - 0.7 * 0.6, 1e-9, "fall continues from the last call, not from the start");
    s = peakHold(s, 0.2, 9000);
    eq(s.value, 0.2, "never below the input");
  }],
  ["peakHold restarts the hold on a new high", () => {
    let s = peakHold(undefined, 0.5, 0);
    s = peakHold(s, 0.9, 1000);
    eq([s.value, s.at], [0.9, 1000], "a higher level takes over");
    s = peakHold(s, 0.1, 2400);
    eq(s.value, 0.9, "held 1.4 s after the new high");
    s = peakHold(s, 0.9, 2450);
    eq(s.at, 2450, "an equal level renews the hold");
    eq(peakHold(undefined, 7, 0).value, 1, "input is clamped to 1");
    eq(peakHold(undefined, -1, 0).value, 0, "and to 0");
  }],
  ["litSegments lights one segment for any signal", () => {
    eq(litSegments(0, 40), 0, "silence");
    eq(litSegments(0.001, 40), 1, "a trace of signal");
    eq(litSegments(0.5, 40), 20, "half");
    eq(litSegments(1, 40), 40, "full");
    eq(litSegments(3, 40), 40, "over full");
    eq(litSegments(-1, 40), 0, "negative");
  }],
  ["segmentZone is green below 0 dB and yellow above, with no red", () => {
    const zones = Array.from({ length: 20 }, (_, i) => segmentZone(i, 20));
    eq(zones.filter((z) => z === "red").length, 0, "red segments of 20");
    eq(zones.filter((z) => z === "yellow").length, 6, "yellow segments of 20");
    eq([zones[0], zones[13], zones[14], zones[19]], ["green", "green", "yellow", "yellow"], "order");
  }],
  ["meterDb follows the console's printed scale", () => {
    eq([meterDb(0), meterDb(0.701), meterDb(1), meterDb(2), meterDb(-1)], [-60, 0, 15, 15, -60], "ends and 0 dB");
    near(meterDb(0.85), 5.97, 0.05, "between +3 and +9");
    near(meterDb(0.754), 1.59, 0.05, "the Acoustic channel's bar, read as about +1.5 on the console");
    near(meterDb(0.25), -25.1, 0.1, "between -30 and -21");
  }],
  ["groupStrips makes banks of eight with labels", () => {
    const g = groupStrips(demoStrips);
    eq(g.map((x) => x.label), ["CH 1–8", "CH 9–16", "CH 17–24", "CH 25–32", "CH 33–38", "FX", "AUX 1–8", "AUX 9–16", "GRP", "MAIN"], "labels");
    eq(g.map((x) => x.strips.length), [8, 8, 8, 8, 6, 8, 8, 8, 8, 2], "sizes");
    eq(g[9].strips.map((s) => s.label), ["L", "R"], "main");
    eq(g[4].strips[5], { id: "in.38", label: "38" }, "last channel");
    eq(new Set(g.map((x) => x.key)).size, g.length, "keys are unique");
    eq(groupStrips(["in.1", "what.3", "fx.1"]).length, 2, "unknown kinds are left out");
    eq(groupStrips([]), [], "nothing in, nothing out");
    const outs = groupStrips([...range("aux", 1, 16), ...range("pq", 1, 8), ...range("matrix", 1, 8), ...range("group", 1, 8), "main.l", "main.c", "main.r"]);
    eq(outs.map((x) => x.label), ["AUX 1–8", "AUX 9–16", "PQ", "MTX", "GRP", "MAIN"], "the real console's Outputs page");
    eq(outs[5].strips.map((s) => s.label), ["L", "C", "R"], "main left, centre, right");
  }],
  ["layout fits a wide screen in one row", () => {
    const g = groupStrips(demoStrips);
    const p = layout(g, 1600, 700);
    eq(p.cells.length, 72, "cells");
    eq(new Set(p.cells.map((c) => c.top)).size, 1, "rows");
    eq(p.height, 700, "height");
    ok(p.cell >= layoutDefaults.minCell, `cell ${p.cell} is under the minimum`);
    const last = p.cells[71];
    ok(last.x + last.w <= 1600, "the last strip runs off the right edge");
    ok(p.cells[0].x >= 0, "the first strip starts off the left edge");
    for (let i = 1; i < p.cells.length; i++) ok(p.cells[i].x >= p.cells[i - 1].x + p.cells[i - 1].w, `strips ${i - 1} and ${i} overlap`);
    ok(p.cells[0].h > 500, "meters should use the height");
  }],
  ["layout wraps on a phone and may grow taller than the screen", () => {
    const g = groupStrips(demoStrips);
    const p = layout(g, 375, 600);
    const tops = [...new Set(p.cells.map((c) => c.top))];
    ok(tops.length >= 4, `only ${tops.length} rows at 375 px`);
    ok(p.height >= tops.length * layoutDefaults.minRowH, "rows are shorter than the minimum");
    ok(p.height > 600, "should need scrolling");
    for (const c of p.cells) ok(c.x >= 0 && c.x + c.w <= 375, `${c.id} is outside the screen`);
    ok(p.cell >= layoutDefaults.minCell, `cell ${p.cell} is under the minimum`);
    // No bank is split across rows.
    for (const bank of g) {
      const rows = new Set(p.cells.filter((c) => bank.strips.some((s) => s.id === c.id)).map((c) => c.top));
      eq(rows.size, 1, `rows used by ${bank.label}`);
    }
    eq(p.labels.length, g.length, "one label per bank");
  }],
  ["layout spreads strips evenly over the rows", () => {
    const p = layout(groupStrips(demoStrips), 1024, 700);
    const perRow = {};
    for (const c of p.cells) perRow[c.top] = (perRow[c.top] || 0) + 1;
    const counts = Object.values(perRow);
    eq(counts.length, 2, "rows at 1024 px");
    ok(Math.min(...counts) >= 30, `rows are lopsided: ${counts}`);
  }],
  ["layout of one bank uses wide meters, and of nothing is empty", () => {
    const g = groupStrips(demoStrips).slice(0, 1);
    const p = layout(g, 1024, 700, { maxCell: 96 });
    eq(p.cell, 96, "cell");
    eq(layout([], 1024, 700).cells, [], "no strips");
  }],
  ["a socket silent past the limit is given up on", () => {
    eq([silentTooLong(1000, 1000 + idleLimit), silentTooLong(1000, 1001 + idleLimit), silentTooLong(0, 2500)], [false, true, false], "silentTooLong");
    ok(idleLimit >= 3 * 2000, "the limit allows three missed 2 s heartbeats");
  }],
  ["nextDelay doubles up to five seconds", () => {
    eq([nextDelay(500), nextDelay(1000), nextDelay(4000), nextDelay(5000)], [1000, 2000, 5000, 5000], "delays");
  }],
];

// A ControlStore with a clock and timers the test drives by hand.
function harness(opts = {}) {
  const h = { t: 0, sent: [], timers: [], up: true, changed: [], errors: [] };
  h.store = new ControlStore({
    interval: 100,
    send: (m) => (h.up ? (h.sent.push(m), true) : false),
    now: () => h.t,
    setTimer: (fn, ms) => {
      const timer = { fn, at: h.t + ms };
      h.timers.push(timer);
      return timer;
    },
    clearTimer: (timer) => {
      h.timers = h.timers.filter((x) => x !== timer);
    },
    ...opts,
  });
  h.store.onchange = (id) => h.changed.push(id);
  h.store.onerror = (id, message) => h.errors.push(id + ": " + message);
  // advance moves the clock, firing timers that come due.
  h.advance = (ms) => {
    const end = h.t + ms;
    for (;;) {
      const next = h.timers.filter((x) => x.at <= end).sort((a, b) => a.at - b.at)[0];
      if (!next) break;
      h.timers = h.timers.filter((x) => x !== next);
      h.t = next.at;
      next.fn();
    }
    h.t = end;
  };
  h.values = () => h.sent.map((m) => m.value);
  h.store.load({ "in.6.fader": { id: "in.6.fader", value: -8.1 }, "in.6.mute": { id: "in.6.mute", value: false } });
  return h;
}

tests.push(
  ["fader scale: marks are evenly spaced and convert both ways", () => {
    MARKS.forEach((db, i) => {
      const pos = 1 - i / (MARKS.length - 1);
      eq(posToDb(pos), db, `dB at mark ${i}`);
      near(dbToPos(db), pos, 1e-9, `position of ${db} dB`);
    });
    eq(posToDb(0.005), OFF, "the very bottom is off");
    eq(posToDb(-1), OFF, "below the bottom");
    eq(posToDb(2), 12, "above the top");
    eq(dbToPos(-1000), 0, "far below the scale");
    eq(dbToPos(50), 1, "above the scale");
    eq(dbToPos(undefined), 0, "no value");
  }],
  ["fader scale: every position round-trips to within a tenth of a dB", () => {
    for (let i = 0; i <= 2000; i++) {
      const pos = i / 2000;
      const db = posToDb(pos);
      eq(Math.round(db * 10) / 10, db, `posToDb(${pos}) is rounded to a tenth`);
      if (db === OFF) continue;
      near(posToDb(dbToPos(db)), db, 0.1001, `round trip at ${pos}`);
    }
    for (let i = 1; i <= 2000; i++) ok(posToDb(i / 2000) >= posToDb((i - 1) / 2000), `scale goes down at ${i / 2000}`);
    near(posToDb(dbToPos(-8.1)), -8.1, 1e-9, "-8.1 dB");
    near(posToDb(dbToPos(-63.5)), -63.5, 1e-9, "-63.5 dB, below the -40 mark");
  }],
  ["readouts", () => {
    eq([formatDb(3), formatDb(0), formatDb(-8.1), formatDb(OFF), formatDb(-0.04), formatDb(undefined)], ["+3.0", "0.0", "-8.1", "-∞", "0.0", ""], "formatDb");
    eq([formatDb(-8.1, true), formatDb(OFF, true)], ["≈-8.1", "-∞"], "approximate values");
    eq(MARKS.map(formatMark), ["+12", "+6", "0", "-5", "-10", "-20", "-40", "∞"], "scale marks");
    eq([formatPan(0), formatPan(-100), formatPan(37), formatPan(undefined)], ["C", "L100", "R37", ""], "formatPan");
  }],
  ["dragging moves by the finger's travel, a quarter as far in FINE", () => {
    near(dragPos(0.5, 100, 400), 0.75, 1e-9, "up 100 px of 400");
    near(dragPos(0.5, -100, 400), 0.25, 1e-9, "down 100 px");
    near(dragPos(0.5, 100, 400, true), 0.5625, 1e-9, "fine");
    eq([dragPos(0.9, 500, 400), dragPos(0.1, -500, 400)], [1, 0], "stops at the ends");
    eq(dragPos(0.5, 100, 0), 0.5, "no travel, no movement");
    eq([dragPan(0, 50, 100), dragPan(0, -25, 100), dragPan(0, 50, 100, true), dragPan(90, 50, 100)], [100, -50, 25, 100], "pan");
  }],
  ["a held control shows the finger's value, not the console's", () => {
    const h = harness();
    eq(h.store.value("in.6.fader"), -8.1, "at rest");
    ok(h.store.grab("in.6.fader"), "grab");
    h.store.move("in.6.fader", -5);
    h.store.change({ id: "in.6.fader", value: -7.4 }); // the console's read-back
    eq(h.store.value("in.6.fader"), -5, "while held");
    ok(h.store.held("in.6.fader"), "held");
  }],
  ["after release it keeps the user's value until the server answers", () => {
    const h = harness();
    h.store.grab("in.6.fader");
    h.store.move("in.6.fader", -5);
    h.store.release("in.6.fader");
    const seq = h.sent[h.sent.length - 1].seq;
    h.store.change({ id: "in.6.fader", value: -6.2 }); // an older value, late
    eq(h.store.value("in.6.fader"), -5, "waiting for the ack");
    ok(h.store.pending("in.6.fader"), "pending");
    h.store.reply({ type: "ack", seq, id: "in.6.fader", value: -5 });
    eq([h.store.value("in.6.fader"), h.store.pending("in.6.fader")], [-5, false], "acked");
    h.store.change({ id: "in.6.fader", value: -4.9, approx: true });
    eq([h.store.value("in.6.fader"), h.store.approx("in.6.fader")], [-4.9, true], "then the console's value shows again");
  }],
  ["answers to older requests are ignored", () => {
    const h = harness();
    h.store.grab("in.6.fader");
    h.store.move("in.6.fader", -5); // sent
    h.advance(100);
    h.store.move("in.6.fader", -3); // sent
    h.store.release("in.6.fader");
    eq(h.values(), [-5, -3], "sent");
    h.store.reply({ type: "ack", seq: h.sent[0].seq, id: "in.6.fader", value: -5 });
    eq([h.store.value("in.6.fader"), h.store.pending("in.6.fader")], [-3, true], "after the first ack");
    h.store.reply({ type: "ack", seq: h.sent[0].seq, id: "in.6.fader", superseded: true });
    eq(h.store.pending("in.6.fader"), true, "a superseded ack of an old request changes nothing");
    h.store.reply({ type: "ack", seq: h.sent[1].seq, id: "in.6.fader", value: -3 });
    eq([h.store.value("in.6.fader"), h.store.pending("in.6.fader")], [-3, false], "after the last ack");
  }],
  ["an error puts the console's value back and reports it", () => {
    const h = harness();
    h.store.tap("in.6.mute", true);
    eq([h.store.value("in.6.mute"), h.store.pending("in.6.mute")], [true, true], "optimistic");
    h.store.reply({ type: "error", seq: h.sent[0].seq, id: "in.6.mute", message: "the screen did not respond" });
    eq([h.store.value("in.6.mute"), h.store.pending("in.6.mute")], [false, false], "reverted");
    eq(h.errors, ["in.6.mute: the screen did not respond"], "reported");
  }],
  ["the send throttle: first move at once, then one per interval, then the last", () => {
    const h = harness();
    h.store.grab("in.6.fader");
    for (let i = 1; i <= 25; i++) {
      h.store.move("in.6.fader", -i); // a move every 10 ms for 250 ms
      h.advance(10);
    }
    // Sends at 0, 100 and 200 ms, each with the newest value by then.
    eq(h.sent.map((m) => m.value), [-1, -10, -20], "while dragging");
    h.store.release("in.6.fader");
    eq(h.values(), [-1, -10, -20, -25], "release sends the final value");
    h.advance(1000);
    eq(h.values().length, 4, "nothing more afterwards");
    eq(h.timers.length, 0, "no timer left running");
  }],
  ["the send throttle: nothing is sent twice, or when nothing moved", () => {
    const h = harness();
    h.store.grab("in.6.fader");
    h.store.release("in.6.fader");
    eq(h.sent.length, 0, "a touch with no movement");
    h.store.grab("in.6.fader");
    h.store.move("in.6.fader", -8.1);
    eq(h.sent.length, 0, "a move to the same value");
    h.store.move("in.6.fader", -4);
    h.store.release("in.6.fader");
    eq(h.values(), [-4], "the value already sent is not repeated on release");
    h.store.grab("in.6.fader");
    h.advance(30);
    h.store.move("in.6.fader", -2); // 30 ms after the last send: waits
    eq(h.values(), [-4], "inside the interval");
    h.advance(70);
    eq(h.values(), [-4, -2], "sent when the interval is up, while still held");
  }],
  ["read-only and unknown controls cannot be changed", () => {
    const h = harness();
    eq([h.store.grab("in.9.fader"), h.store.tap("in.9.mute", true)], [false, false], "unknown control");
    h.store.readOnly = true;
    eq([h.store.grab("in.6.fader"), h.store.tap("in.6.mute", true)], [false, false], "read-only");
    eq(h.sent.length, 0, "nothing sent");
    eq(h.store.value("in.6.mute"), false, "value unchanged");
    h.store.readOnly = false;
    h.store.writable = ["fx"];
    eq([h.store.grab("in.6.fader"), h.store.canWrite("in.6.mute")], [false, false], "group not writable");
    h.store.writable = ["in", "fx"];
    eq(h.store.canWrite("in.6.mute"), true, "group writable");
  }],
  ["an unread control can be tapped when asked (the direct out level, spec 51)", () => {
    const h = harness();
    eq(h.store.tap("in.6.direct.level", 6), false, "refused by default");
    eq(h.store.tap("in.6.direct.level", 6, { unread: true }), true, "sent with unread");
    eq(h.sent.map((m) => [m.id, m.value]), [["in.6.direct.level", 6]], "the set");
    h.store.readOnly = true;
    eq(h.store.tap("in.6.direct.level", 3, { unread: true }), false, "never on a read-only server");
  }],
  ["a name kept from the last run is unconfirmed until the console gives it", () => {
    const h = harness();
    h.store.change({ id: "in.6.name", value: "Hat", from: "cache" });
    eq([h.store.value("in.6.name"), h.store.unconfirmed("in.6.name")], ["Hat", true], "from the cache");
    h.store.change({ id: "in.6.name", value: "Hat", from: "console" });
    eq(h.store.unconfirmed("in.6.name"), false, "read from the console");
    eq(h.store.unconfirmed("in.9.name"), false, "unknown control");
  }],
  ["with the server gone, changes do not stick", () => {
    const h = harness();
    h.up = false;
    h.store.grab("in.6.fader");
    h.store.move("in.6.fader", -3);
    eq(h.store.value("in.6.fader"), -3, "shown while held");
    h.store.release("in.6.fader");
    eq([h.store.value("in.6.fader"), h.store.pending("in.6.fader")], [-8.1, false], "back to the console's value");
    h.up = true;
    h.store.tap("in.6.mute", true);
    h.store.disconnected();
    eq([h.store.value("in.6.mute"), h.store.pending("in.6.mute")], [false, false], "a lost connection drops what was pending");
  }],
  ["a request never answered stops being pending", () => {
    const h = harness();
    h.store.tap("in.6.mute", true);
    h.advance(9000);
    ok(h.store.pending("in.6.mute"), "still waiting at 9 s");
    h.advance(2000);
    eq([h.store.pending("in.6.mute"), h.store.value("in.6.mute")], [false, false], "given up at 11 s");
  }],
  ["a new state forgets controls that are gone", () => {
    const h = harness();
    h.store.load({ "in.7.fader": { id: "in.7.fader", value: 0 } });
    eq(h.store.ids(), ["in.7.fader"], "ids");
    eq(h.store.has("in.6.fader"), false, "gone");
  }],
  ["strips sort by kind then number", () => {
    eq(sortStrips(["vca.1", "in.10", "fx.2", "in.2", "main", "aux.1", "group.3", "matrix.1", "pq.2"]), ["in.2", "in.10", "fx.2", "aux.1", "pq.2", "matrix.1", "group.3", "vca.1"], "order, with the master left out");
    eq([stripOf("in.6.fader"), stripOf("main.mute")], [["in.6", "fader"], ["main", "mute"]], "stripOf");
  }],
  ["send ids split into strip, aux and part", () => {
    eq(sendOf("in.6.send.3.level"), { strip: "in.6", aux: 3, part: "level" }, "level");
    eq(sendOf("in.25.send.16.pre"), { strip: "in.25", aux: 16, part: "pre" }, "pre");
    eq([sendOf("in.6.fader"), sendOf("aux.3.fader"), sendOf("in.6.send.3.gain"), sendOf("fx.1.send.3.on")], [null, null, null, null], "others");
  }],
  ["the USER bank keeps console order and leaves out strips the show lacks", () => {
    const order = ["in.1", "in.5", "in.9", "in.12", "fx.1"];
    eq(pick(order, ["in.12", "in.40", "in.5", "fx.1"]), ["in.5", "in.12", "fx.1"], "picked");
    eq(pick(order, []), [], "empty bank");
  }],
  ["toggling a strip adds or removes it and leaves the old list alone", () => {
    const ids = ["in.5"];
    eq(toggle(ids, "in.9"), ["in.5", "in.9"], "added");
    eq(toggle(ids, "in.5"), [], "removed");
    eq(ids, ["in.5"], "the list given");
  }],
  ["the USER bank is saved per page and survives damaged data", () => {
    const data = new Map();
    const storage = { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) };
    saveBank("inputs", { on: true, ids: ["in.5", "in.9"] }, storage);
    eq(loadBank("inputs", storage), { on: true, ids: ["in.5", "in.9"] }, "round trip");
    eq(loadBank("outputs", storage), { on: false, ids: [] }, "the other page");
    data.set("userbank.outputs", "{not json");
    eq(loadBank("outputs", storage), { on: false, ids: [] }, "bad JSON");
    data.set("userbank.outputs", JSON.stringify({ on: "yes", ids: ["vca.1", 7] }));
    eq(loadBank("outputs", storage), { on: false, ids: ["vca.1"] }, "wrong types");
    eq(loadBank("inputs", null), { on: false, ids: [] }, "no storage");
    saveBank("inputs", { on: true, ids: [] }, { setItem() { throw new Error("full"); } });
  }],
  ["EQ graph: frequency and gain map to the axes and back", () => {
    near(freqToX(20), 0, 1e-9, "20 Hz");
    near(freqToX(20000), 1, 1e-9, "20 kHz");
    near(freqToX(632.5), 0.5, 1e-3, "the middle of a log axis");
    near(freqToX(5), 0, 1e-9, "below the axis");
    for (const f of [20, 141, 1000, 3480, 20000]) near(xToFreq(freqToX(f)), f, 1e-6, `${f} Hz round trip`);
    eq([gainToY(18), gainToY(0), gainToY(-18), gainToY(40)], [0, 0.5, 1, 0], "gain to y");
    for (const g of [-18, -3.9, 0, 6, 18]) near(yToGain(gainToY(g)), g, 1e-9, `${g} dB round trip`);
  }],
  ["EQ graph: values round as the console shows them", () => {
    eq([roundFreq(141.4), roundFreq(999.6), roundFreq(3484), roundFreq(5), roundFreq(30000)], [141, 1000, 3480, 20, 20000], "frequency");
    eq([formatFreq(141), formatFreq(3480), formatFreq(20000)], ["141 Hz", "3.48 kHz", "20.00 kHz"], "formatFreq");
    eq([formatGain(3.9), formatGain(0), formatGain(-0.04), formatGain(-6.5)], ["+3.9 dB", "0.0 dB", "0.0 dB", "-6.5 dB"], "formatGain");
    eq(formatQ(1.89), "Q 1.89", "formatQ");
  }],
  ["EQ graph: a drag moves by the finger's travel, and FINE by a quarter", () => {
    eq(dragFreq(1000, 0, 600), 1000, "no travel");
    near(dragFreq(20, 300, 600), 632, 1, "half the width from 20 Hz");
    eq(dragFreq(1000, 6000, 600), 20000, "stops at the top");
    eq(dragGain(0, 100, 360), 10, "100 px up of 360 is 10 dB");
    eq(dragGain(0, 100, 360, true), 2.5, "FINE");
    eq(dragGain(10, 1000, 360), 18, "stops at +18");
    eq(dragGain(0, 100, 0), 0, "no height");
    near(posToQ(qToPos(1.89)), 1.89, 0.01, "Q round trip");
    eq(dragQ(1, 100, 200), 10, "half the travel is a factor of ten");
    eq(dragQ(1, -1000, 200), 0.1, "stops at the bottom");
  }],
  ["EQ curve: a bell peaks at its frequency and leaves the ends alone", () => {
    const bell = { type: "bell", freq: 1000, gain: 6, q: 1 };
    near(bandDb(bell, 1000), 6, 1e-6, "at the centre");
    ok(Math.abs(bandDb(bell, 20)) < 0.1 && Math.abs(bandDb(bell, 20000)) < 0.1, "far from the centre");
    near(bandDb({ ...bell, gain: -6 }, 1000), -6, 1e-6, "a cut");
    near(bandDb(bell, 500) + bandDb({ ...bell, gain: -6 }, 500), 0, 1e-6, "a cut undoes a boost");
    ok(bandDb({ ...bell, q: 4 }, 1500) < bandDb(bell, 1500), "a higher Q is narrower");
    eq(bandDb({ ...bell, gain: 0 }, 700), 0, "no gain is flat");
  }],
  ["EQ curve: shelves and the high-pass", () => {
    const lo = { type: "loshelf", freq: 100, gain: 6, q: 0.7 };
    near(bandDb(lo, 20), 6, 0.5, "a low shelf lifts the bottom");
    near(bandDb(lo, 100), 3, 0.01, "half its gain at its frequency");
    near(bandDb(lo, 20000), 0, 0.01, "and leaves the top");
    const hi = { type: "hishelf", freq: 8000, gain: -6, q: 0.7 };
    near(bandDb(hi, 20000), -6, 1.5, "a high shelf cuts the top");
    near(bandDb(hi, 8000), -3, 0.01, "half its gain at its frequency");
    near(bandDb(hi, 20), 0, 0.01, "and leaves the bottom");
    const hpf = { type: "hpf", freq: 100 };
    near(bandDb(hpf, 100), -3.01, 0.01, "-3 dB at the high-pass frequency");
    near(bandDb(hpf, 50), -12.3, 0.1, "12 dB an octave below it");
    near(bandDb(hpf, 5000), 0, 0.01, "flat well above it");
  }],
  ["EQ curve: bands add up, and flat bands give a flat curve", () => {
    const flat = [{ type: "bell", freq: 400, gain: 0, q: 1 }, { type: "hishelf", freq: 8000, gain: 0, q: 0.7 }];
    for (const f of [20, 400, 8000, 20000]) eq(curveDb(flat, f), 0, `flat at ${f}`);
    const a = { type: "bell", freq: 1000, gain: 6, q: 1 };
    const b = { type: "bell", freq: 1000, gain: -2, q: 1 };
    near(curveDb([a, b], 1000), 4, 1e-6, "two bands at one frequency");
    eq(curveDb([], 1000), 0, "no bands");
  }],
  ["input gain and delay scales", () => {
    eq(posToGain(0), 10, "mic gain bottom");
    eq(posToGain(0, LINE_GAIN), -20, "line gain bottom");
    eq(posToGain(1, LINE_GAIN), 18, "line gain top");
    near(posToGain(gainToPos(5.4, LINE_GAIN), LINE_GAIN), 5.4, 0.05, "line gain round trip");
    eq(posToGain(1), 60, "gain top");
    for (const g of [10, 23.5, 41.2, 60]) near(posToGain(gainToPos(g)), g, 0.05, `gain ${g} round trip`);
    eq(posToDelay(0), 0, "delay bottom");
    eq(posToDelay(1), 250, "delay top");
    ok(delayToPos(10) > 0.15, "the first 10 ms get over 15% of the travel");
    for (const d of [0, 4.2, 33.3, 250]) near(posToDelay(delayToPos(d)), d, 0.05, `delay ${d} round trip`);
    eq(dragByPos(20, 50, 200, gainToPos, posToGain), 32.5, "a quarter of the travel is 12.5 dB");
    eq(dragByPos(20, 50, 200, gainToPos, posToGain, true), 23.1, "FINE is a quarter");
    eq(dragByPos(30, 900, 200, gainToPos, posToGain), 60, "clamped at the top");
    eq(formatInputGain(31), "+31.0 dB", "gain text");
    eq(formatDelay(4.2), "4.7 ft · 4.2 ms", "delay text");
    eq(formatDelay(250), "282.5 ft · 250.0 ms", "delay max reads as the console does");
    eq(formatInputGain(-3), "-3.0 dB", "negative gain text");
  }],
  ["stereo offset and width", () => {
    eq(offsetToPos(0), 0.5, "offset centre");
    for (const d of [-20, -1.3, 0, 6.5, 20]) near(posToOffset(offsetToPos(d)), d, 0.05, `offset ${d} round trip`);
    eq(formatOffset(0), "0.0 dB", "offset text");
    eq(formatOffset(-1.5), "-1.5 dB", "negative offset text");
    eq(widthToPos(0), 0.5, "Mono is the centre");
    for (const w of [-100, -30, 0, 45, 100]) eq(posToWidth(widthToPos(w)), w, `width ${w} round trip`);
    eq([formatWidth(0), formatWidth(100), formatWidth(-100), formatWidth(45), formatWidth(-30)], ["Mono", "Stereo", "RvrStr", "+45", "-30"], "width text");
    eq([formatLevel(OFF), formatLevel(0), formatLevel(12), formatLevel(-6.04), formatLevel(undefined)], ["-∞ dB", "0.0 dB", "+12.0 dB", "-6.0 dB", ""], "direct out level text");
    eq(DIRECT_LEVELS.map(formatStep), ["0", "+3", "+6", "+9", "+12"], "direct out level buttons");
  }],
  ["tint palette: 48 different colours", () => {
    eq(PALETTE.length, 48, "size");
    eq(new Set(PALETTE).size, 48, "unique");
    for (const c of PALETTE) ok(/^#[0-9a-f]{6}$/.test(c), `bad colour ${c}`);
    eq(hslHex(0, 1, 0.5), "#ff0000", "red");
    eq(hslHex(120, 1, 0.5), "#00ff00", "green");
    eq(hslHex(240, 1, 0.5), "#0000ff", "blue");
  }],
  ["tint text: dark on light, light on dark", () => {
    eq(textOn("#ffffff"), "#0d0f10", "white");
    eq(textOn("#202020"), "#f2f4f5", "dark grey");
  }],
  ["tints: kept, damaged and refused", () => {
    const data = new Map();
    const storage = { getItem: (k) => data.get(k) ?? null, setItem: (k, v) => data.set(k, v) };
    eq(loadTints(storage), {}, "empty");
    let m = setTint({}, "in.5", "#c9782e");
    m = setTint(m, "in.9", "#123456");
    saveTints(m, storage);
    eq(loadTints(storage), { "in.5": "#c9782e", "in.9": "#123456" }, "round trip");
    eq(setTint(m, "in.5", null), { "in.9": "#123456" }, "none removes");
    eq(setTint({}, "in.1", "red"), {}, "not a colour");
    data.set("tints", "{not json");
    eq(loadTints(storage), {}, "bad JSON");
    data.set("tints", JSON.stringify({ "in.1": "#abcdef", "in.2": 7, "in.3": "blue" }));
    eq(loadTints(storage), { "in.1": "#abcdef" }, "bad entries dropped");
    data.set("tints", "[1,2]");
    eq(loadTints(storage), {}, "an array");
    const refuse = { getItem: () => { throw new Error("no"); }, setItem: () => { throw new Error("full"); } };
    eq(loadTints(refuse), {}, "refused read");
    saveTints({ "in.1": "#abcdef" }, refuse); // must not throw
    eq(loadTints(null), {}, "no storage");
  }],
  ["dynamics scales", () => {
    eq([sig3(1.333), sig3(308.4), sig3(4970), sig3(12.64)], [1.33, 308, 4970, 12.6], "three figures");
    const [lo, hi] = RANGES.comp.attack;
    eq([logToPos(lo, lo, hi), logToPos(hi, lo, hi)], [0, 1], "log ends");
    for (const v of [0.1, 1.33, 10, 200]) near(posToLog(logToPos(v, lo, hi), lo, hi), v, v * 0.006, `attack ${v} round trip`);
    eq(posToLog(2, 1.25, 100), 100, "clamped");
    eq(posToLin(linToPos(-19, -40, 20), -40, 20), -19, "threshold round trip");
    eq(posToLin(0.5, 0, 100, 1), 50, "knee in whole steps");
    eq([step("release", 66.5), step("hold", 11.2), step("release", 1505), step("attack", 0.0205), step("attack", 1.3333), step("ratio", 2.5)], [67, 11, 1510, 0.021, 1.33, 2.5], "the console's typed steps");
  }],
  ["dynamics text, as the console shows it", () => {
    eq([formatDynDb(-19), formatDynDb(6), formatDynDb(0)], ["-19.0 dB", "+6.0 dB", "0.0 dB"], "dB");
    eq([formatMs(0.1), formatMs(0.041), formatMs(1.33), formatMs(5), formatMs(308), formatMs(4000)], ["100 µs", "41.0 µs", "1.33 ms", "5.00 ms", "308 ms", "4.00 s"], "times");
    eq([formatRatio(12.6), formatRatio(2), formatRatio(100)], ["12.6:1", "2.00:1", "100:1"], "ratios");
    eq([formatHz(961), formatHz(4970), formatHz(20000)], ["961 Hz", "4.97 kHz", "20.0 kHz"], "frequencies");
    eq([mode("comp", 4), mode("comp", 100), mode("gate", 100), mode("gate", 3)], ["COMP", "LIMIT", "GATE", "EXP"], "modes");
  }],
  ["dynamics curves", () => {
    eq(compGR(-30, -20, 4, 0), 0, "below the threshold nothing is reduced");
    eq(compGR(-10, -20, 4, 0), 7.5, "10 dB over at 4:1 is reduced by 7.5 dB");
    near(compGR(-20, -20, 4, 100), 1.875, 0.001, "a soft knee starts reducing before the threshold");
    eq(curve("comp", { threshold: -20, ratio: 4, knee: 0, gain: 3 }, -10), -14.5, "output with make-up gain");
    eq(gateGR(-10, -30, 100, -20), 0, "above the threshold the gate is open");
    eq(gateGR(-40, -30, 100, -20), 20, "a gate closes to its range");
    eq(gateGR(-32, -30, 3, -80), 4, "an expander falls at its ratio");
    eq(curve("gate", { threshold: -30, ratio: 100, range: -20 }, -40), -60, "gate output");
  }],
);

// run runs every test and returns [{ name, error }]; error is "" on a pass.
export function run() {
  return tests.map(([name, fn]) => {
    try {
      fn();
      return { name, error: "" };
    } catch (e) {
      return { name, error: String(e.message || e) };
    }
  });
}
