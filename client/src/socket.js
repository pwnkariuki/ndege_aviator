const WS_URL =
  (typeof import.meta !== 'undefined' && import.meta.env && import.meta.env.VITE_WS_URL) ||
  `ws://127.0.0.1:4000/ws`;
  // Uses 127.0.0.1 to explicitly target the backend on port 4000,
  // independent of the frontend's port (5173 in dev, localhost in prod).
  // Set VITE_WS_URL env var to override for different deployments.

const handlersByEvent = new Map();
let socketRef = null;
let connected = false;
let shouldReconnect = true;
let queue = [];
let tokenRef = null;

function getHandlers(event) {
  if (!handlersByEvent.has(event)) handlersByEvent.set(event, new Set());
  return handlersByEvent.get(event);
}

function sendRaw(event, data) {
  const payload = JSON.stringify({ event, data });
  const ws = socketRef;
  if (ws && connected) {
    ws.send(payload);
    return true;
  }
  queue.push({ event, data });
  return false;
}

function flushQueue() {
  const ws = socketRef;
  const q = queue;
  queue = [];
  if (!ws || !connected) return;
  for (const item of q) {
    ws.send(JSON.stringify({ event: item.event, data: item.data }));
  }
}

function createSocket() {
  const ws = new WebSocket(WS_URL);
  socketRef = ws;
  ws.onopen = () => {
    connected = true;
    flushQueue();
  };
  ws.onclose = () => {
    connected = false;
    if (shouldReconnect) {
      shouldReconnect = true;
      setTimeout(() => createSocket(), 1500);
    }
  };
  ws.onmessage = (message) => {
    let parsed;
    try {
      parsed = JSON.parse(message.data);
    } catch (err) {
      return;
    }
    const event = parsed && parsed.event;
    if (!event) return;
    const set = handlersByEvent.get(event);
    if (!set) return;
    for (const fn of Array.from(set)) {
      try {
        fn(parsed.data);
      } catch (err) {
        // ignore handler errors
      }
    }
  };
  ws.onerror = () => {
    try {
      ws.close();
    } catch (err) {}
  };
  return ws;
}

function ensureSocket() {
  if (!socketRef) {
    shouldReconnect = true;
    socketRef = createSocket();
  }
  return socketRef;
}

export function emit(event, data) {
  const ws = ensureSocket();
  const sent = sendRaw(event, data);
  if (!sent) {
    if (ws && !connected) {
      const handler = () => {
        ws.removeEventListener('open', handler);
        sendRaw(event, data);
      };
      ws.addEventListener('open', handler);
    }
  }
}

export function on(event, fn) {
  const set = getHandlers(event);
  set.add(fn);
  return () => {
    set.delete(fn);
  };
}

export function off(event, fn) {
  const set = handlersByEvent.get(event);
  if (set) set.delete(fn);
}

export function connect() {
  if (!socketRef) socketRef = createSocket();
  const ws = socketRef;
  if (ws.readyState === WebSocket.OPEN) {
    flushQueue();
  }
  return ws;
}

export function close() {
  shouldReconnect = false;
  const ws = socketRef;
  socketRef = null;
  connected = false;
  if (ws) {
    try {
      ws.close();
    } catch (err) {}
  }
}

export function init(token) {
  tokenRef = token;
  const ws = ensureSocket();
  emit('auth', token);
  return ws;
}

export function socketConnect() {
  return connect();
}

export function socketClose() {
  return close();
}

export { WS_URL };
