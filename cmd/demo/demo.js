const script = document.currentScript;
const base = new URL(script.src).pathname.replace(/\/demo\.js$/, "");
const root = document.documentElement;
root.style.visibility = "hidden";

const startKey = "rwe-demo-start";
const started = Number(sessionStorage.getItem(startKey)) || Date.now();
sessionStorage.setItem(startKey, String(started));
const elapsed = () => Date.now() - started;

const realFetch = window.fetch.bind(window);
const timeline = realFetch(`${base}/timeline.json`).then((res) => res.json());

const stepNow = (tl) => tl.steps.findLastIndex((at) => at <= elapsed());

const statusNow = (job) => {
  const t = elapsed();
  return t < job.start ? "queued" : t < job.finish ? "running" : job.status;
};

const route = (url) => {
  const u = new URL(url, location.href);
  if (!u.pathname.startsWith(base)) return null;
  const path = u.pathname.slice(base.length);
  if (path === "/ui/") {
    return {
      kind: "list",
      status: u.searchParams.get("status") || "all",
      workspace: u.searchParams.get("workspace") || "all",
    };
  }
  if (path === "/jobs/events") return { kind: "events" };
  const id = "([0-9a-f-]{36})";
  for (const [kind, pattern] of [
    ["page", `^/ui/jobs/${id}/?$`],
    ["job", `^/jobs/${id}$`],
    ["logs", `^/jobs/${id}/logs$`],
  ]) {
    const match = path.match(pattern);
    if (match) return { kind, id: match[1] };
  }
  return null;
};

const demoFetch = async (url, init) => {
  const tl = await timeline;
  const r = route(url);
  if (r?.kind === "job") {
    const job = tl.jobs[r.id];
    if (!job) return new Response("not found", { status: 404 });
    return Response.json({ id: r.id, status: statusNow(job) });
  }

  let file;
  if (r?.kind === "list") file = `${base}/steps/${stepNow(tl)}/views/${r.status}/${r.workspace}.html`;
  else if (r?.kind === "page") file = `${base}/steps/${stepNow(tl)}/jobs/${r.id}.html`;
  else return realFetch(url, init);

  const res = await realFetch(file);
  const out = new Response(await res.text(), { status: res.status, headers: res.headers });
  Object.defineProperty(out, "url", { value: new URL(url, location.href).href });
  return out;
};

window.fetch = (url, init) => demoFetch(url instanceof Request ? url.url : String(url), init);

class DemoEventSource extends EventTarget {
  constructor(url) {
    super();
    this.url = new URL(url, location.href).href;
    this.timers = [];
    this.closed = false;
    setTimeout(() => this.start(), 0);
  }

  async start() {
    const tl = await timeline;
    const r = route(this.url);
    this.emit("open");
    if (r?.kind === "events") {
      for (const at of tl.steps) {
        if (at > elapsed()) this.later(at - elapsed() + 50, () => this.emit("changed", ""));
      }
    }
    if (r?.kind === "logs") {
      const job = tl.jobs[r.id] ?? { start: 0, finish: 0 };
      const res = await realFetch(`${this.url}.txt`);
      const text = res.ok ? await res.text() : "";
      const lines = text ? text.replace(/\n$/, "").split("\n") : [];
      const each = (job.finish - job.start) / (lines.length + 1);
      lines.forEach((line, i) => {
        this.later(job.start + each * (i + 1) - elapsed(), () => this.emit("message", line));
      });
      this.later(job.finish - elapsed() + 50, () => this.emit("done", ""));
    }
  }

  later(ms, fn) {
    this.timers.push(setTimeout(fn, Math.max(0, ms)));
  }

  emit(type, data) {
    if (this.closed) return;
    const event = data === undefined ? new Event(type) : new MessageEvent(type, { data });
    this[`on${type}`]?.(event);
    this.dispatchEvent(event);
  }

  close() {
    this.closed = true;
    for (const timer of this.timers) clearTimeout(timer);
  }
}

window.EventSource = DemoEventSource;

const ago = (ms) => {
  const s = Math.max(0, Math.floor(ms / 1000));
  if (s < 60) return `${s}s ago`;
  if (s < 3600) return `${Math.floor(s / 60)}m ago`;
  if (s < 86400) return `${Math.floor(s / 3600)}h ago`;
  return `${Math.floor(s / 86400)}d ago`;
};

const tick = async () => {
  const now = (await timeline).now + elapsed();
  for (const time of document.querySelectorAll("time[datetime]")) {
    const text = ago(now - Date.parse(time.dateTime));
    if (time.textContent !== text) time.textContent = text;
  }
};

document.addEventListener("DOMContentLoaded", async () => {
  try {
    const kind = route(location.href)?.kind;
    if (kind === "list" || kind === "page") {
      const res = await fetch(location.href);
      if (res.ok) {
        const fresh = new DOMParser().parseFromString(await res.text(), "text/html");
        for (const selector of ["main", "header .load"]) {
          const next = fresh.querySelector(selector);
          if (next) document.querySelector(selector)?.replaceWith(next);
        }
        document.title = fresh.title;
      }
    }
  } finally {
    const app = document.createElement("script");
    app.src = script.dataset.app;
    document.head.append(app);
    await tick().catch(() => {});
    root.style.visibility = "";
    setInterval(tick, 1000);
    new MutationObserver(tick).observe(document.body, { childList: true, subtree: true });
  }
});
