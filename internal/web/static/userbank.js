// The USER bank: the strips of one console page the operator chose to
// see alone in the MIX view. It is kept in this browser, one bank per
// page, and follows strip ids ("in.5"), not names (spec 40).

const empty = () => ({ on: false, ids: [] });

function store() {
  try {
    return globalThis.localStorage ?? null;
  } catch {
    return null; // storage is refused, as in a private window
  }
}

// loadBank reads a page's bank: { on, ids }. Missing or damaged data
// gives an empty bank.
export function loadBank(page, storage = store()) {
  try {
    const v = JSON.parse(storage?.getItem("userbank." + page) ?? "null");
    if (!v || !Array.isArray(v.ids)) return empty();
    return { on: v.on === true, ids: v.ids.filter((id) => typeof id === "string") };
  } catch {
    return empty();
  }
}

// saveBank keeps a page's bank. A failure to save is not an error: the
// bank then lasts until the page is closed.
export function saveBank(page, bank, storage = store()) {
  try {
    storage?.setItem("userbank." + page, JSON.stringify({ on: !!bank.on, ids: bank.ids }));
  } catch {
    // storage is full or refused
  }
}

// pick returns the strips of order that are in ids, in order's order.
export function pick(order, ids) {
  const want = new Set(ids);
  return order.filter((id) => want.has(id));
}

// toggle returns ids with id added, or removed if it was there.
export function toggle(ids, id) {
  return ids.includes(id) ? ids.filter((x) => x !== id) : [...ids, id];
}
