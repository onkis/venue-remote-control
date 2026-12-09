// Unit tests for the pure functions in meters.js and ws.js. Open
// /test.html to run them in a browser; `go test ./internal/web` also
// runs them when node is installed.

import { ease, peakHold, litSegments, segmentZone, groupStrips, layout, layoutDefaults } from "./meters.js";
import { nextDelay } from "./ws.js";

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
  ["segmentZone puts red at the top", () => {
    const zones = Array.from({ length: 20 }, (_, i) => segmentZone(i, 20));
    eq(zones.filter((z) => z === "red").length, 2, "red segments of 20");
    eq(zones.filter((z) => z === "yellow").length, 4, "yellow segments of 20");
    eq([zones[0], zones[13], zones[14], zones[17], zones[18], zones[19]], ["green", "green", "yellow", "yellow", "red", "red"], "order");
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
  ["nextDelay doubles up to five seconds", () => {
    eq([nextDelay(500), nextDelay(1000), nextDelay(4000), nextDelay(5000)], [1000, 2000, 5000, 5000], "delays");
  }],
];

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
