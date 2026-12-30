// The METERS view: a meter bridge drawn on one canvas.
//
// The first half of this file is pure functions (tested in
// meters.test.js). The second half is the view, which needs a browser.

// ---- Pure functions ----

const clamp01 = (v) => (v > 1 ? 1 : v > 0 ? v : 0);

// ease moves a shown level towards its target over dtMs. Meters rise
// fast and fall slowly, so a hit is seen but the bar does not flicker.
// The result never passes the target, and reaches it exactly.
export function ease(current, target, dtMs, attackMs = 35, releaseMs = 280) {
  if (dtMs <= 0) return current;
  const tau = target > current ? attackMs : releaseMs;
  const next = target + (current - target) * Math.exp(-dtMs / tau);
  // Land on the target once it is too close to see; otherwise a meter
  // falling to silence would keep its bottom segment lit for ever.
  return Math.abs(next - target) < 0.001 ? target : next;
}

// peakHold keeps the highest level seen for holdMs, then lets it fall
// at fallPerSec (in meter heights per second) until it meets the input.
// State is { value, at, t }: the peak, when it was set, and the time of
// the last call. Pass undefined to start.
export function peakHold(state, input, nowMs, holdMs = 1500, fallPerSec = 0.7) {
  input = clamp01(input);
  if (!state || input >= state.value) return { value: input, at: nowMs, t: nowMs };
  if (nowMs - state.at <= holdMs) return { value: state.value, at: state.at, t: nowMs };
  // Falling: only the time since the hold ended counts.
  const since = nowMs - Math.max(state.t, state.at + holdMs);
  const value = Math.max(input, state.value - (fallPerSec * since) / 1000);
  return { value, at: state.at, t: nowMs };
}

// litSegments is how many of count segments a level lights. Any signal
// at all lights the first segment.
export function litSegments(level, count) {
  level = clamp01(level);
  if (level === 0) return 0;
  return Math.max(1, Math.round(level * count));
}

// meterScale is the console's meter scale: [height from 0 to 1, dB].
// The strip band's small meter is the selected channel's large meter
// shrunk, and that one has a printed scale: measured on the console on
// 13 Dec 2026 with a clipping channel, the two agreed within half a
// percent of the height. Between points the scale is straight.
export const meterScale = [
  [0, -60], [0.07, -50], [0.133, -40], [0.187, -30], [0.303, -21], [0.402, -15],
  [0.502, -9], [0.602, -3], [0.701, 0], [0.801, 3], [0.9, 9], [1, 15],
];

// meterDb is the level in dB at a height of the meter, 0 to 1.
export function meterDb(level) {
  level = clamp01(level);
  for (let i = 1; i < meterScale.length; i++) {
    const [f1, d1] = meterScale[i];
    if (level <= f1) {
      const [f0, d0] = meterScale[i - 1];
      return d0 + ((level - f0) / (f1 - f0)) * (d1 - d0);
    }
  }
  return meterScale[meterScale.length - 1][1];
}

// segmentZone names the colour zone of segment i (0 at the bottom), as
// the console colours its meter: green below 0 dB, yellow from 0 dB up.
// The console has no red zone: it turns the whole bar red when the
// channel clips (drawMeter does the same).
export function segmentZone(i, count) {
  return meterDb((i + 0.5) / count) >= 0 ? "yellow" : "green";
}

const kinds = {
  in: { label: "CH", bank: 8 },
  fx: { label: "FX", bank: 8 },
  aux: { label: "AUX", bank: 8 },
  pq: { label: "PQ", bank: 8 },
  matrix: { label: "MTX", bank: 8 },
  group: { label: "GRP", bank: 8 },
  vca: { label: "VCA", bank: 8 },
  main: { label: "MAIN", bank: 8 },
};

// groupStrips turns the feed's strip ids ("in.6", "fx.2", "main.l")
// into banks for display:
// [{ key, kind, label, strips: [{ id, label }] }].
export function groupStrips(ids) {
  const groups = [];
  let cur = null;
  for (const id of ids) {
    const [kind, rest = ""] = id.split(".");
    const k = kinds[kind];
    if (!k) continue;
    const num = Number(rest);
    const numbered = rest !== "" && Number.isInteger(num);
    const bank = numbered ? Math.floor((num - 1) / k.bank) : 0;
    const key = kind + ":" + bank;
    if (!cur || cur.key !== key) {
      cur = { key, kind, label: k.label, strips: [] };
      groups.push(cur);
    }
    cur.strips.push({ id, label: numbered ? String(num) : rest.toUpperCase() });
  }
  for (const g of groups) {
    const first = g.strips[0].label;
    const last = g.strips[g.strips.length - 1].label;
    const many = groups.filter((o) => o.kind === g.kind).length > 1;
    // "CH 1–8" where a kind has several banks; just "FX" where it has one.
    if (many || g.kind === "in") g.label += " " + (first === last ? first : first + "–" + last);
  }
  return groups;
}

export const layoutDefaults = {
  minCell: 16, // narrowest strip, CSS px
  maxCell: 46,
  groupGap: 14,
  pad: 10,
  labelH: 24, // bank label above each row
  clipH: 6, // clip light
  numberH: 18, // strip number under the meter
  minRowH: 150,
};

// layout places every strip of groups in a width x height area, in as
// few rows as fit. Returns { cells, labels, height, cell }: cells are
// { id, label, x, w, top, h } for the meter column (top and h span the
// meter itself); height can exceed the given height, and then the view
// scrolls.
export function layout(groups, width, height, opts = {}) {
  const o = { ...layoutDefaults, ...opts };
  const inner = Math.max(o.minCell, width - 2 * o.pad);
  const total = groups.reduce((n, g) => n + g.strips.length, 0);
  if (total === 0) return { cells: [], labels: [], height, cell: 0 };

  const widthOf = (row, cell) => row.n * cell + (row.groups.length - 1) * o.groupGap;
  const pack = (limit) => {
    const rows = [];
    let row = null;
    for (const g of groups) {
      const fits = row && widthOf({ n: row.n + g.strips.length, groups: [...row.groups, g] }, o.minCell) <= inner;
      if (!row || !fits || row.n >= limit) {
        row = { n: 0, groups: [] };
        rows.push(row);
      }
      row.groups.push(g);
      row.n += g.strips.length;
    }
    return rows;
  };
  // First find how many rows are needed, then spread strips evenly
  // over that many if that still fits.
  let rows = pack(Infinity);
  if (rows.length > 1) {
    const even = pack(Math.ceil(total / rows.length));
    if (even.length === rows.length) rows = even;
  }

  let cell = o.maxCell;
  for (const row of rows) cell = Math.min(cell, (inner - (row.groups.length - 1) * o.groupGap) / row.n);
  cell = Math.max(4, Math.floor(cell));

  const rowH = Math.max(o.minRowH, Math.floor(height / rows.length));
  const cells = [];
  const labels = [];
  rows.forEach((row, r) => {
    // One row sits in the middle; several rows line up on the left.
    let x = o.pad + (rows.length > 1 ? 0 : Math.max(0, Math.floor((inner - widthOf(row, cell)) / 2)));
    const y = r * rowH;
    const top = y + o.labelH + o.clipH + 4;
    const h = rowH - o.labelH - o.clipH - 4 - o.numberH - 6;
    for (const g of row.groups) {
      labels.push({ text: g.label, kind: g.kind, x, y, w: g.strips.length * cell });
      for (const s of g.strips) {
        cells.push({ id: s.id, label: s.label, kind: g.kind, x, w: cell, top, h, clipY: y + o.labelH });
        x += cell;
      }
      x += o.groupGap;
    }
  });
  return { cells, labels, height: rowH * rows.length, cell };
}

// ---- Levels: the feed's meters, eased for display ----

const clipLatchMs = 2000;

// Levels holds every strip's meter: where the feed says it is, and
// where it is drawn this frame. Every view that draws meters shares one.
export class Levels {
  constructor() {
    this.ids = [];
    this.pages = null; // console page -> Set of strip ids, from the header
    this.page = ""; // the page the last frame was read from
    this.state = new Map(); // id -> { target, peakIn, shown, hold, clipAt }
    this.stale = false;
    this.dyn = null; // the selected channel's gain reduction (specs 49, 50)
    this.onstrips = () => {}; // the strip list or the live page changed
  }

  // setStrips takes the strip ids from the feed's header, and its map
  // of which strips each console page shows (absent in the demo, whose
  // frames carry every strip).
  setStrips(ids, pages) {
    this.ids = ids;
    this.pages = pages ? Object.fromEntries(Object.entries(pages).map(([p, list]) => [p, new Set(list)])) : null;
    this.page = "";
    for (const id of ids) {
      if (!this.state.has(id)) this.state.set(id, { target: 0, peakIn: 0, shown: 0, hold: undefined, clipAt: -Infinity });
    }
    this.onstrips();
  }

  // live reports whether a strip's meter is being read right now. On a
  // real console only the strips of the page on screen are.
  live(id) {
    const on = this.pages?.[this.page];
    return !on || on.has(id);
  }

  // frame takes one "frame" message from the feed.
  frame(m) {
    this.stale = false;
    this.dyn = m.dyn ?? null;
    const now = performance.now();
    for (let i = 0; i < this.ids.length; i++) {
      const s = this.state.get(this.ids[i]);
      if (!s) continue;
      s.target = clamp01(m.levels[i] ?? 0);
      s.peakIn = clamp01(Math.max(m.peaks?.[i] ?? 0, s.target));
      if (m.clip?.[i]) s.clipAt = now;
    }
    if ((m.page ?? "") !== this.page) {
      this.page = m.page ?? "";
      this.onstrips();
    }
  }

  // setStale marks the feed as stopped: meters fall to nothing and dim.
  setStale(stale) {
    this.stale = stale;
    if (stale) this.dyn = null;
    if (stale) for (const s of this.state.values()) s.target = s.peakIn = 0;
  }

  // step eases one strip towards its target and returns what to draw:
  // { shown, peak, clip }, or undefined for a strip with no meter.
  step(id, now, dt) {
    const s = this.state.get(id);
    if (!s) return undefined;
    if (s.at !== now) {
      s.shown = ease(s.shown, s.target, dt);
      s.hold = peakHold(s.hold, Math.max(s.peakIn, s.shown), now);
      s.at = now;
    }
    return { shown: s.shown, peak: s.hold.value, clip: now - s.clipAt < clipLatchMs };
  }
}

// drawMeter draws one segmented meter with its bottom at the bottom of
// the h-tall box at (x, top), and returns the y of its true bottom.
export function drawMeter(ctx, colors, x, top, w, h, level, stale) {
  const pitch = h >= 260 ? 5 : 4; // segment plus its 1px gap
  const count = Math.max(4, Math.floor(h / pitch));
  const lit = litSegments(level.shown, count);
  const peakSeg = level.peak > 0.01 ? litSegments(level.peak, count) - 1 : -1;
  const bottom = top + count * pitch;
  ctx.globalAlpha = stale ? 0.4 : 1;
  for (let i = 0; i < count; i++) {
    const on = i < lit || i === peakSeg;
    if (!on) ctx.fillStyle = colors.off;
    else if (level.clip) ctx.fillStyle = colors.red; // as the console: all red while clipping
    else {
      const zone = segmentZone(i, count);
      ctx.fillStyle = zone === "green" && (i === lit - 1 || i === peakSeg) ? colors.greenHot : colors[zone];
    }
    ctx.fillRect(x, bottom - (i + 1) * pitch, w, pitch - 1);
  }
  ctx.globalAlpha = 1;
  return bottom;
}

// ---- The METERS view ----

export class MeterBridge {
  constructor(canvas, scroller, levels) {
    this.canvas = canvas;
    this.scroller = scroller;
    this.levels = levels;
    this.ctx = canvas.getContext("2d");
    this.groups = [];
    this.filter = null; // a group key, or null for every bank
    this.present = () => true;
    this.plan = null;
    this.last = 0;
    this.raf = 0;
    this.colors = readColors();
    this.tick = this.tick.bind(this);
    new ResizeObserver(() => this.relayout()).observe(scroller);
    document.fonts?.ready.then(() => this.relayout());
  }

  // setPresent takes a function that says whether the show has a strip.
  setPresent(fn) {
    this.present = fn;
    this.regroup();
  }

  // selectBank shows one bank alone, or every bank for null.
  selectBank(key) {
    this.filter = key;
    this.scroller.scrollTop = 0;
    this.relayout();
  }

  // banks lists the groups for the drawer.
  banks() {
    return [{ key: null, label: "ALL", pressed: this.filter === null }, ...this.groups.map(({ key, kind, label }) => ({ key, kind, label, pressed: this.filter === key }))];
  }

  regroup() {
    const before = JSON.stringify(this.groups);
    const l = this.levels;
    this.groups = groupStrips(l.ids.filter((id) => this.present(id) && l.live(id)));
    if (this.filter && !this.groups.some((g) => g.key === this.filter)) this.filter = null;
    if (JSON.stringify(this.groups) !== before) {
      this.relayout();
      this.onbanks?.();
    }
  }

  start() {
    if (!this.raf) {
      this.last = 0;
      this.raf = requestAnimationFrame(this.tick);
    }
  }

  stop() {
    cancelAnimationFrame(this.raf);
    this.raf = 0;
  }

  relayout() {
    const width = this.scroller.clientWidth;
    const height = this.scroller.clientHeight;
    if (!width || !height) return;
    const groups = this.filter ? this.groups.filter((g) => g.key === this.filter) : this.groups;
    // One bank on its own can use wider meters.
    this.plan = layout(groups, width, height, this.filter ? { maxCell: 96 } : {});
    const dpr = window.devicePixelRatio || 1;
    this.canvas.style.width = width + "px";
    this.canvas.style.height = this.plan.height + "px";
    this.canvas.width = Math.round(width * dpr);
    this.canvas.height = Math.round(this.plan.height * dpr);
    this.ctx.setTransform(dpr, 0, 0, dpr, 0, 0);
    this.colors = readColors();
    this.draw(performance.now(), 0);
  }

  tick(now) {
    const dt = this.last ? Math.min(now - this.last, 100) : 0;
    this.last = now;
    this.draw(now, dt);
    this.raf = requestAnimationFrame(this.tick);
  }

  draw(now, dt) {
    const { ctx, plan, colors } = this;
    if (!plan) return;
    ctx.clearRect(0, 0, this.canvas.width, this.canvas.height);
    ctx.textBaseline = "middle";

    for (const l of plan.labels) {
      ctx.fillStyle = colors.dim;
      ctx.font = `600 13px ${colors.font}`;
      ctx.textAlign = "left";
      ctx.fillText(l.text, l.x + 1, l.y + 10, Math.max(l.w - 2, 10));
      ctx.fillStyle = colors.accent[l.kind] ?? colors.dim;
      ctx.fillRect(l.x, l.y + 19, l.w - 2, 2);
    }

    const stale = this.levels.stale;
    const numberSize = Math.max(10, Math.min(15, Math.floor(plan.cell * 0.62)));
    for (const c of plan.cells) {
      const level = this.levels.step(c.id, now, dt);
      if (!level) continue;
      const barW = Math.max(3, Math.min(c.w - 4, 30));
      const x = Math.round(c.x + (c.w - barW) / 2);
      const bottom = drawMeter(ctx, colors, x, c.top, barW, c.h, level, stale);

      ctx.globalAlpha = stale ? 0.4 : 1;
      ctx.fillStyle = level.clip ? colors.red : colors.off;
      ctx.fillRect(x, c.clipY, barW, 4);
      ctx.globalAlpha = 1;

      ctx.fillStyle = colors.text;
      ctx.font = `600 ${numberSize}px ${colors.font}`;
      ctx.textAlign = "center";
      ctx.fillText(c.label, c.x + c.w / 2, bottom + 11, c.w);
    }
  }
}

export function readColors() {
  const css = getComputedStyle(document.documentElement);
  const v = (name) => css.getPropertyValue(name).trim();
  return {
    green: v("--meter-green"),
    greenHot: v("--meter-green-hot"),
    yellow: v("--meter-yellow"),
    red: v("--meter-red"),
    off: v("--meter-off"),
    text: v("--text"),
    dim: v("--text-dim"),
    font: v("--font-label"),
    accent: {
      in: v("--accent-in"),
      fx: v("--accent-fx"),
      aux: v("--accent-aux"),
      pq: v("--accent-pq"),
      matrix: v("--accent-matrix"),
      group: v("--accent-group"),
      vca: v("--accent-vca"),
      main: v("--accent-main"),
    },
  };
}
