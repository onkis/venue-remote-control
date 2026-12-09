// The shell: top bar, drawer, banners, and the views inside them.

import { connect } from "./ws.js";
import { MeterBridge } from "./meters.js";

const $ = (id) => document.getElementById(id);

// Views in tab order. A view gets a tab when its spec is built.
const views = [{ id: "meters", label: "METERS" }];
let current = "meters";

const tabs = $("tabs");
for (const v of views) {
  const b = document.createElement("button");
  b.type = "button";
  b.textContent = v.label;
  b.dataset.view = v.id;
  b.onclick = () => show(v.id);
  tabs.append(b);
}

function show(id) {
  current = id;
  for (const b of tabs.children) {
    if (b.dataset.view === id) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
  for (const v of views) $(v.id + "-view").hidden = v.id !== id;
  if (id === "meters") bridge.start();
  else bridge.stop();
}

// ---- Drawer ----

const toggle = $("drawer-toggle");
function setDrawer(open) {
  document.body.classList.toggle("drawer-open", open);
  toggle.setAttribute("aria-expanded", String(open));
}
toggle.onclick = () => setDrawer(!document.body.classList.contains("drawer-open"));
const narrow = window.matchMedia("(max-width: 700px)");

function renderBanks() {
  const el = $("banks");
  el.textContent = "";
  const add = (key, label, kind) => {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = label;
    b.setAttribute("aria-pressed", String(bridge.filter === key));
    if (kind) b.style.setProperty("--accent", `var(--accent-${kind})`);
    b.onclick = () => {
      bridge.setFilter(key);
      renderBanks();
      if (narrow.matches) setDrawer(false);
    };
    el.append(b);
  };
  add(null, "ALL");
  for (const g of bridge.banks()) add(g.key, g.label, g.kind);
}

// ---- Status: light, badge, banner ----

const status = {
  controlUp: false,
  metersUp: false,
  everUp: false,
  console: null, // the last status from /ws
  staleReason: "", // from the meter feed
};

function renderStatus() {
  const up = status.controlUp && status.metersUp;
  const stale = status.staleReason || (status.console?.stale ? status.console.stale_reason : "");
  const light = $("light");
  const banner = $("banner");

  let state = "ok";
  let label = "Connected";
  if (!up) {
    state = "down";
    label = status.everUp ? "Lost the server. Reconnecting…" : "Connecting to the server…";
  } else if (stale) {
    state = "stale";
    label = "Meters paused: " + stale;
  }
  light.className = state;
  light.setAttribute("aria-label", label);
  banner.hidden = state === "ok";
  banner.className = state;
  banner.textContent = state === "ok" ? "" : label;

  $("page").textContent = up && status.console?.connected && status.console.page ? status.console.page + " page" : "";
  bridge.setStale(state !== "ok");
  // The banner changes the height left for the view.
  bridge.relayout();
}

function renderHello(m) {
  const badge = $("badge");
  badge.hidden = false;
  badge.className = m.demo ? "demo" : "readonly";
  badge.textContent = m.demo ? "DEMO" : "LIVE";
  badge.title = m.demo ? "A pretend console" : "Console software " + (m.version || "unknown");
}

// ---- Views ----

const bridge = new MeterBridge($("meters-canvas"), $("meters-view"));
bridge.onbanks = renderBanks;

// The show's strips, learned from control ids: "in.6.mute" -> "in.6".
// The real console's meter feed lists channels the show does not use;
// they have no controls, so they are left out.
const strips = new Set();
let haveState = false;
function learn(ids) {
  let grew = false;
  for (const id of ids) {
    const strip = id.slice(0, id.lastIndexOf("."));
    if (!strips.has(strip)) {
      strips.add(strip);
      grew = true;
    }
  }
  if (grew || !haveState) {
    haveState = true;
    bridge.setPresent((id) => strips.size === 0 || strips.has(id) || strips.has(id.split(".")[0]));
  }
}

// ---- Sockets ----

connect("/ws", {
  onopen() {
    status.controlUp = true;
    status.everUp = true;
    renderStatus();
  },
  onclose() {
    status.controlUp = false;
    renderStatus();
  },
  onmessage(m) {
    switch (m.type) {
      case "hello":
        renderHello(m);
        break;
      case "state":
        status.console = m.status;
        learn(Object.keys(m.controls));
        renderStatus();
        break;
      case "status":
        status.console = m.status;
        renderStatus();
        break;
      case "change":
        learn(m.changes.map((c) => c.id));
        break;
    }
  },
});

connect("/ws/meters", {
  onopen() {
    status.metersUp = true;
    status.staleReason = "";
    renderStatus();
  },
  onclose() {
    status.metersUp = false;
    renderStatus();
  },
  onmessage(m) {
    switch (m.type) {
      case "meters":
        bridge.setStrips(m.strips);
        renderBanks();
        break;
      case "frame":
        if (status.staleReason) {
          status.staleReason = "";
          renderStatus();
        }
        bridge.frame(m);
        break;
      case "stale":
        status.staleReason = m.reason;
        renderStatus();
        break;
    }
  },
});

document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible" && current === "meters") bridge.start();
  else bridge.stop();
});

setDrawer(false);
renderBanks();
show(current);
renderStatus();
