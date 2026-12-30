// The shell: top bar, drawer, banners, and the views inside them.

import { connect } from "./ws.js";
import { Levels, MeterBridge } from "./meters.js";
import { ControlStore } from "./controls.js";
import { MixView } from "./mix.js";
import { ChannelView } from "./channel.js";
import { toggle as toggleStrip } from "./userbank.js";

const $ = (id) => document.getElementById(id);

// ---- Shared state ----

const status = {
  controlUp: false,
  metersUp: false,
  everUp: false,
  console: null, // the last status from /ws
  staleReason: "", // from the meter feed
};

let control = null; // the /ws socket, set below
const levels = new Levels();
// A held fader sends its newest value every 20 ms. With --hold-faders
// each held move takes under a millisecond on the server, and even
// without it the Hub keeps only the newest queued value per control.
// An EQ number is typed on the console, which takes far longer, so a
// held EQ handle sends at most every 60 ms (spec 45).
const store = new ControlStore({ send: (m) => !!control && control.send(m), interval: (id) => (/\.(eq|hpf|comp|gate)\.|\.input\.(gain|offset|width)$|\.delay\.ms$|^in\.\d+\.pan$/.test(id) ? 60 : 20) });

// ---- Views ----

const bridge = new MeterBridge($("meters-canvas"), $("meters-view"), levels);
const mix = new MixView($("mix-view"), store, levels);
const channel = new ChannelView($("channel-view"), store, levels);

// Views in tab order. A view gets a tab when its spec is built.
// AUX SENDS is the MIX view with one aux's sends on the channel faders.
const views = [
  { id: "mix", label: "MIX", view: mix, el: "mix-view" },
  { id: "sends", label: "AUX SENDS", view: mix, el: "mix-view" },
  { id: "channel", label: "CHANNEL", view: channel, el: "channel-view" },
  { id: "meters", label: "METERS", view: bridge, el: "meters-view" },
];
let aux = Number(localStorage.getItem("aux")) || 1; // the aux AUX SENDS last showed
mix.onaux = (n) => {
  aux = n;
  localStorage.setItem("aux", String(n));
};
let demo = false;
let sendsAsked = false; // a sweep for sends is asked for once
let sendsPaged = false; // the Inputs page was asked for on this visit to AUX SENDS
let current = views.some((v) => "#" + v.id === location.hash) ? location.hash.slice(1) : "mix";
const active = () => views.find((v) => v.id === current).view;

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
  history.replaceState(null, "", "#" + id);
  for (const b of tabs.children) {
    if (b.dataset.view === id) b.setAttribute("aria-current", "page");
    else b.removeAttribute("aria-current");
  }
  const shown = views.find((v) => v.id === id);
  for (const v of views) {
    if (v.view !== shown.view) v.view.stop();
    $(v.el).hidden = v.el !== shown.el;
  }
  if (shown.view === mix) {
    const have = mix.auxes();
    mix.setAux(id === "sends" ? (have.includes(aux) || !have.length ? aux : have[0]) : 0);
  }
  $("fine").hidden = shown.view !== mix && shown.view !== channel;
  sendsPaged = false;
  if (id === "sends") wantSends();
  if (id === "channel") wantInputs();
  active().relayout?.();
  active().start();
  renderBanks();
}

levels.onstrips = () => {
  bridge.regroup();
  mix.rebuild();
  channel.rebuild();
};

// Tapping an input channel's name in MIX selects it on the console and
// opens CHANNEL (spec 42). The view follows the console's selection, so
// it opens even when this server may not change it.
mix.onscribble = (strip) => {
  if (store.value("console.selected") !== strip && !store.tap("console.selected", strip)) {
    say(store.readOnly ? "This server is read-only: select the channel on the console." : "The channel could not be selected.");
  }
  show("channel");
};
bridge.onbanks = renderBanks;
mix.onbanks = renderBanks;

store.onchange = (id) => {
  if (id === "snapshot.current") {
    renderSnapshot();
    return;
  }
  mix.controlChanged(id);
  channel.controlChanged(id);
  if (id.endsWith(".fader") || id.endsWith(".mute")) bridge.regroup();
};
store.onerror = (id, message) => say(message);

// The real console's meter feed lists channels the show does not use;
// they have no controls, so the bridge leaves them out. The main mix's
// meters (main.l, main.r) belong to no numbered strip.
bridge.setPresent((id) => store.ids().length === 0 || store.has(id + ".mute") || store.has(id + ".fader") || id.startsWith("main."));

// ---- FINE ----

const fine = $("fine");
fine.onclick = () => {
  const on = fine.getAttribute("aria-pressed") !== "true";
  fine.setAttribute("aria-pressed", String(on));
  mix.setFine(on);
  channel.setFine(on);
};

// ---- Drawer ----

const toggle = $("drawer-toggle");
function setDrawer(open) {
  document.body.classList.toggle("drawer-open", open);
  toggle.setAttribute("aria-expanded", String(open));
}
toggle.onclick = () => setDrawer(!document.body.classList.contains("drawer-open"));
const narrow = window.matchMedia("(max-width: 700px)");

// The bank buttons belong to the view on screen: in MIX they scroll
// the bay, in METERS they show one bank alone.
function renderBanks() {
  const box = $("banks");
  box.textContent = "";
  for (const bank of active().banks()) {
    const b = document.createElement("button");
    b.type = "button";
    b.textContent = bank.label;
    b.setAttribute("aria-pressed", String(bank.pressed));
    if (bank.kind) b.style.setProperty("--accent", `var(--accent-${bank.kind})`);
    b.onclick = () => {
      active().selectBank(bank.key);
      renderBanks();
      if (narrow.matches) setDrawer(false);
    };
    box.append(b);
  }
  renderUserBank(box);
}

// ---- USER bank (spec 40) ----

// USER shows only the strips picked for this console page; EDIT opens
// the picker. Both are in MIX only.
const picker = $("user-picker");
let pickerPage = ""; // the console page the open picker is for

function renderUserBank(box) {
  const bank = active() === mix ? mix.userBank() : null;
  if (!bank) return;
  const row = document.createElement("div");
  row.className = "user-bank";
  const user = document.createElement("button");
  user.type = "button";
  user.textContent = "USER";
  user.title = bank.ids.length ? "Show only the strips you picked for this page" : "Pick the strips to show";
  user.setAttribute("aria-pressed", String(bank.on));
  user.onclick = () => {
    if (!bank.ids.length) {
      openPicker();
      return;
    }
    mix.setUser(!bank.on);
    if (narrow.matches) setDrawer(false);
  };
  const edit = document.createElement("button");
  edit.type = "button";
  edit.className = "edit";
  edit.textContent = "EDIT";
  edit.title = "Pick the strips in the USER bank";
  edit.onclick = openPicker;
  row.append(user, edit);
  box.append(row);
}

function openPicker() {
  const bank = mix.userBank();
  if (!bank || picker.open) return;
  pickerPage = bank.page;
  $("user-picker-title").textContent = "USER bank: " + (consolePages.find((p) => p.id === bank.page)?.label ?? bank.page);
  const box = picker.querySelector(".picks");
  box.textContent = "";
  for (const g of bank.groups) {
    const h = document.createElement("h3");
    h.textContent = g.label;
    h.style.setProperty("--accent", `var(--accent-${g.kind})`);
    const grid = document.createElement("div");
    grid.className = "pick-grid";
    for (const s of g.strips) {
      const b = document.createElement("button");
      b.type = "button";
      b.dataset.strip = s.id;
      const num = document.createElement("span");
      num.className = "num";
      num.textContent = s.label;
      const name = document.createElement("span");
      name.className = "name";
      name.textContent = s.name;
      b.append(num, name);
      b.setAttribute("aria-pressed", String(bank.ids.includes(s.id)));
      b.onclick = () => {
        const ids = toggleStrip(mix.userBank().ids, s.id);
        mix.setUserIds(ids);
        b.setAttribute("aria-pressed", String(ids.includes(s.id)));
      };
      grid.append(b);
    }
    box.append(h, grid);
  }
  picker.showModal();
}

$("user-clear").onclick = () => {
  mix.setUserIds([]);
  for (const b of picker.querySelectorAll(".pick-grid button")) b.setAttribute("aria-pressed", "false");
};
$("user-done").onclick = () => picker.close();
// A tap outside the box closes it, as DONE does.
picker.addEventListener("click", (e) => {
  if (e.target === picker) picker.close();
});
// Closing with strips picked shows them: that is why they were picked.
picker.addEventListener("close", () => {
  const bank = mix.userBank();
  if (!bank || bank.page !== pickerPage || !bank.ids.length) return;
  mix.setUser(true);
  if (narrow.matches) setDrawer(false);
});

// ---- Console page switch ----

// The console shows input meters on its Inputs page and output meters
// on its Outputs page, never both. These buttons change the page on the
// console itself (F1 and F2 there), so the operator sees it change too.
const consolePages = [
  { id: "inputs", label: "INPUTS" },
  { id: "outputs", label: "OUTPUTS" },
];
let pageSeq = 0;
let pagePending = "";
let notice = ""; // a short-lived message, such as a refused change
let noticeTimer = 0;

function renderPages() {
  const now = status.console?.connected ? status.console.page : "";
  for (const box of document.querySelectorAll(".pages")) {
    box.textContent = "";
    for (const p of consolePages) {
      const b = document.createElement("button");
      b.type = "button";
      b.textContent = p.label;
      b.title = `Show the ${p.label.toLowerCase()} page on the console's own screen`;
      b.setAttribute("aria-pressed", String(now === p.id));
      b.disabled = !status.controlUp || !status.console?.connected || pagePending !== "";
      b.onclick = () => {
        if (now === p.id) return;
        pagePending = p.id;
        pageSeq = store.nextSeq();
        if (!control.send({ type: "set", seq: pageSeq, id: "console.page", value: p.id })) pagePending = "";
        renderPages();
      };
      box.append(b);
    }
  }
}

function say(text) {
  notice = text;
  clearTimeout(noticeTimer);
  noticeTimer = setTimeout(() => {
    notice = "";
    renderStatus();
  }, 5000);
  renderStatus();
}

// ---- Snapshots ----

// PREV and NEXT, in the drawer, recall the snapshot before or after the last recalled
// one, as the Previous and Next switches on the console do. One tap
// recalls: there is no second tap to confirm (spec 39).
let snapSeq = 0;
let snapPending = ""; // "next" or "prev" while the console has not answered

function renderSnapshot() {
  const name = store.value("snapshot.current");
  const label = $("snapshot");
  label.hidden = typeof name !== "string" || name === "";
  // The console sends a picture of its status bar's row; the demo, text.
  const picture = !label.hidden && name.startsWith("data:image/");
  label.classList.toggle("picture", picture);
  if (picture) {
    let img = label.firstElementChild;
    if (!img) {
      label.textContent = "";
      img = label.appendChild(document.createElement("img"));
      img.alt = "Last recalled snapshot";
    }
    if (img.src !== name) img.src = name;
  } else {
    label.textContent = label.hidden ? "" : name;
  }
  $("snap-box").hidden = store.readOnly;
  const off = !!snapPending || store.readOnly || !status.controlUp || !status.console?.connected;
  $("snap-prev").disabled = off;
  $("snap-next").disabled = off;
  // The tapped button shows the yellow dot until the console answers.
  $("snap-prev").classList.toggle("pending", snapPending === "prev");
  $("snap-next").classList.toggle("pending", snapPending === "next");
}

function stepSnapshot(dir) {
  if (snapPending) return;
  snapSeq = store.nextSeq();
  snapPending = control.send({ type: "set", seq: snapSeq, id: "snapshot.step", value: dir }) ? dir : "";
  renderSnapshot();
}
$("snap-prev").onclick = () => stepSnapshot("prev");
$("snap-next").onclick = () => stepSnapshot("next");

// ---- Aux sends ----

// The console shows a channel's sends only on its Inputs page, with
// that channel selected. Opening AUX SENDS shows that page and, if no
// send has been read yet, asks once for the sweep that reads them all.
function wantSends() {
  if (current !== "sends" || demo || !status.controlUp || !status.console?.connected) return;
  if (!wantInputs()) return;
  if (sendsAsked || store.readOnly || status.console.names_total > 0) return;
  sendsAsked = true;
  if (store.ids().some((id) => id.includes(".send."))) return;
  namesSeq = store.nextSeq();
  control.send({ type: "set", seq: namesSeq, id: "names.sweep", value: true });
}

// wantInputs asks the console for its Inputs page, where a channel's
// sends and EQ are, for AUX SENDS and CHANNEL. It reports whether the
// console is on that page now.
function wantInputs() {
  if ((current !== "sends" && current !== "channel") || demo || !status.controlUp || !status.console?.connected) return false;
  if (status.console.page !== "inputs") {
    // Once per visit: the operator, or a write to the aux master on the
    // Outputs page, may move the console away again.
    if (!pagePending && !sendsPaged) {
      sendsPaged = true;
      pagePending = "inputs";
      pageSeq = store.nextSeq();
      if (!control.send({ type: "set", seq: pageSeq, id: "console.page", value: "inputs" })) pagePending = "";
      renderPages();
    }
    return false;
  }
  return true;
}

// ---- Names ----

let namesSeq = 0;
$("read-names").addEventListener("click", () => {
  namesSeq = store.nextSeq();
  control.send({ type: "set", seq: namesSeq, id: "names.sweep", value: true });
});

// ---- Status: light, badge, banner ----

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
  } else if (notice) {
    state = "stale";
    label = notice;
  }
  light.className = state;
  light.setAttribute("aria-label", label);
  banner.hidden = state === "ok";
  banner.className = state;
  banner.textContent = state === "ok" ? "" : label;

  // The switch already shows Inputs and Outputs; name any other page.
  const page = up && status.console?.connected ? status.console.page : "";
  const sweeping = up && status.console?.names_total > 0;
  $("page").textContent = sweeping
    ? `Reading ${current === "sends" ? "sends" : "names"} ${status.console.names_done}/${status.console.names_total}`
    : page && !consolePages.some((p) => p.id === page) ? page + " page" : "";
  $("read-names").disabled = !up || !!stale || sweeping || store.readOnly;
  renderPages();
  renderSnapshot();
  wantSends();
  if (current === "channel") wantInputs();
  mix.setPage(page);
  // The picker lists one page's strips; it does not outlive the page.
  if (picker.open && mix.userBank()?.page !== pickerPage) {
    pickerPage = "";
    picker.close();
  }
  renderBanks();
  levels.setStale(!up || !!stale);
  // The banner changes the height left for the view.
  bridge.relayout();
}

function renderHello(m) {
  const badge = $("badge");
  badge.hidden = false;
  badge.className = m.demo ? "demo" : "";
  badge.textContent = m.demo ? "DEMO" : m.read_only ? "LIVE · READ ONLY" : "LIVE";
  badge.classList.toggle("readonly", !m.demo && !!m.read_only);
  badge.title = m.demo ? "A pretend console" : "Console software " + (m.version || "unknown") + (m.read_only ? ". Faders and buttons show the console but cannot change it." : m.writable ? ". Faders, mutes and solos change the console." : "");
  demo = !!m.demo;
  store.readOnly = !!m.read_only;
  store.writable = m.writable || null;
  $("names-box").hidden = !!m.demo; // the demo's names are always known
  mix.lockChanged();
  channel.lockChanged();
  renderSnapshot();
}

// ---- Sockets ----

control = connect("/ws", {
  onopen() {
    status.controlUp = true;
    status.everUp = true;
    renderStatus();
  },
  onclose() {
    status.controlUp = false;
    pagePending = "";
    snapPending = "";
    store.disconnected();
    renderStatus();
  },
  onmessage(m) {
    switch (m.type) {
      case "hello":
        renderHello(m);
        break;
      case "state":
        status.console = m.status;
        store.load(m.controls);
        mix.rebuild();
        channel.rebuild();
        if (current === "sends") show(current); // the auxes are known now
        bridge.regroup();
        renderStatus();
        break;
      case "status":
        status.console = m.status;
        renderStatus();
        break;
      case "change":
        for (const c of m.changes) store.change(c);
        break;
      case "ack":
      case "error":
        if (m.seq === pageSeq && pagePending) {
          pagePending = "";
          if (m.type === "error") say("The console page did not change: " + m.message);
          else renderPages();
        } else if (m.seq === snapSeq && snapPending) {
          snapPending = "";
          if (m.type === "error") say("No snapshot was recalled: " + m.message);
          renderSnapshot();
        } else if (m.seq === namesSeq && m.id === "names.sweep") {
          if (m.type === "error") say("Names were not read: " + m.message);
        } else if (!store.reply(m) && m.type === "error" && !m.id) {
          say(m.message);
        }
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
        levels.setStrips(m.strips, m.pages);
        break;
      case "frame":
        if (status.staleReason) {
          status.staleReason = "";
          renderStatus();
        }
        levels.frame(m);
        break;
      case "stale":
        status.staleReason = m.reason;
        renderStatus();
        break;
    }
  },
});

// ---- No zooming ----

// A mixer zoomed in by accident hides faders. Safari on iPad ignores
// the viewport tag's user-scalable=no, so its pinch gesture is refused
// here, as is any two-finger move that is not on a fader or pan (two
// faders at once must still work) and Ctrl-wheel on a desktop trackpad.
for (const type of ["gesturestart", "gesturechange", "gestureend"]) {
  document.addEventListener(type, (e) => e.preventDefault(), { passive: false });
}
document.addEventListener(
  "touchmove",
  (e) => {
    if (e.touches.length > 1 && e.cancelable) e.preventDefault();
  },
  { passive: false },
);
document.addEventListener("dblclick", (e) => e.preventDefault());
document.addEventListener(
  "wheel",
  (e) => {
    if (e.ctrlKey) e.preventDefault();
  },
  { passive: false },
);

document.addEventListener("visibilitychange", () => {
  if (document.visibilityState === "visible") active().start();
  else for (const v of views) v.view.stop();
});

// The drawer starts open. On a narrow screen it lies over the view, so
// there it starts closed.
setDrawer(!narrow.matches);
show(current);
renderStatus();
