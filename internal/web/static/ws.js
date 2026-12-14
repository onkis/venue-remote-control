// A WebSocket that reconnects by itself.

// nextDelay is the wait before the next attempt: doubling, up to 5 s.
export function nextDelay(ms) {
  return Math.min(ms * 2, 5000);
}

const firstDelay = 500;

// The server sends something on every socket at least every 2 s (a
// "ping" when it has nothing else). A socket silent for this long is
// dead, even if the browser still calls it open: an iPad was seen to
// sit on such a socket for good, showing whatever it last heard.
export const idleLimit = 7000;

// silentTooLong reports whether an open socket last heard from at
// `heard` should be given up on at `now`.
export function silentTooLong(heard, now, limit = idleLimit) {
  return now - heard > limit;
}

// connect opens path and keeps it open. handlers: onopen(), onclose(),
// onmessage(object). Returns { send(object) -> bool, close(), connected }.
export function connect(path, handlers) {
  let ws = null;
  let timer = 0;
  let delay = firstDelay;
  let done = false;
  let heard = 0; // when the socket last opened or said anything

  function url() {
    return (location.protocol === "https:" ? "wss://" : "ws://") + location.host + path;
  }

  function open() {
    clearTimeout(timer);
    if (done) return;
    const sock = new WebSocket(url());
    ws = sock;
    heard = performance.now();
    sock.onopen = () => {
      delay = firstDelay;
      heard = performance.now();
      handlers.onopen?.();
    };
    sock.onmessage = (e) => {
      heard = performance.now();
      let m;
      try {
        m = JSON.parse(e.data);
      } catch {
        return;
      }
      handlers.onmessage?.(m);
    };
    sock.onclose = () => {
      if (ws !== sock) return;
      ws = null;
      handlers.onclose?.();
      if (done) return;
      timer = setTimeout(open, delay);
      delay = nextDelay(delay);
    };
  }

  // drop gives up on a socket that has gone silent and opens another
  // at once. Its own close event, if it ever comes, is ignored.
  function drop() {
    const sock = ws;
    if (!sock) return;
    ws = null;
    try {
      sock.close();
    } catch {}
    handlers.onclose?.();
    delay = firstDelay;
    open();
  }
  const watchdog = setInterval(() => {
    if (!done && ws && silentTooLong(heard, performance.now())) drop();
  }, 1000);

  // A tablet coming back from sleep should not wait out the backoff.
  function wake() {
    if (document.visibilityState === "visible" && !ws && !done) {
      delay = firstDelay;
      open();
    }
  }
  document.addEventListener("visibilitychange", wake);
  window.addEventListener("online", wake);

  open();
  return {
    send(obj) {
      if (ws && ws.readyState === WebSocket.OPEN) {
        ws.send(JSON.stringify(obj));
        return true;
      }
      return false;
    },
    close() {
      done = true;
      clearTimeout(timer);
      clearInterval(watchdog);
      document.removeEventListener("visibilitychange", wake);
      window.removeEventListener("online", wake);
      ws?.close();
    },
    get connected() {
      return !!ws && ws.readyState === WebSocket.OPEN;
    },
  };
}
