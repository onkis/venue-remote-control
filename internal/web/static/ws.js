// A WebSocket that reconnects by itself.

// nextDelay is the wait before the next attempt: doubling, up to 5 s.
export function nextDelay(ms) {
  return Math.min(ms * 2, 5000);
}

const firstDelay = 500;

// connect opens path and keeps it open. handlers: onopen(), onclose(),
// onmessage(object). Returns { send(object) -> bool, close(), connected }.
export function connect(path, handlers) {
  let ws = null;
  let timer = 0;
  let delay = firstDelay;
  let done = false;

  function url() {
    return (location.protocol === "https:" ? "wss://" : "ws://") + location.host + path;
  }

  function open() {
    clearTimeout(timer);
    if (done) return;
    const sock = new WebSocket(url());
    ws = sock;
    sock.onopen = () => {
      delay = firstDelay;
      handlers.onopen?.();
    };
    sock.onmessage = (e) => {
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
      document.removeEventListener("visibilitychange", wake);
      window.removeEventListener("online", wake);
      ws?.close();
    },
    get connected() {
      return !!ws && ws.readyState === WebSocket.OPEN;
    },
  };
}
