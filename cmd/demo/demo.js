const base = new URL(document.currentScript.src).pathname.replace(/\/demo\.js$/, "");

const listView = (url) => {
  const u = new URL(url, location.href);
  if (u.pathname !== `${base}/ui/` || !u.search) return url;
  const status = u.searchParams.get("status") || "all";
  const workspace = u.searchParams.get("workspace") || "all";
  return `${base}/ui/views/${status}/${workspace}.html`;
};

const realFetch = window.fetch;
window.fetch = (url, init) => realFetch(listView(url), init);

class DemoEventSource extends EventTarget {
  constructor(url) {
    super();
    this.url = new URL(url, location.href).href;
    this.closed = false;
    setTimeout(() => this.start(), 0);
  }

  async start() {
    this.emit("open");
    if (!this.url.endsWith("/logs")) return;
    const res = await realFetch(`${this.url}.txt`);
    const text = res.ok ? await res.text() : "";
    for (const line of text.split("\n").slice(0, text.endsWith("\n") ? -1 : undefined)) {
      this.emit("message", line);
    }
    this.emit("done", "");
  }

  emit(type, data) {
    if (this.closed) return;
    const event = data === undefined ? new Event(type) : new MessageEvent(type, { data });
    this[`on${type}`]?.(event);
    this.dispatchEvent(event);
  }

  close() {
    this.closed = true;
  }
}

window.EventSource = DemoEventSource;

if (location.pathname === `${base}/ui/` && location.search) {
  document.documentElement.style.visibility = "hidden";
  document.addEventListener("DOMContentLoaded", async () => {
    try {
      const res = await fetch(location.href);
      if (!res.ok) return;
      const fresh = new DOMParser().parseFromString(await res.text(), "text/html");
      for (const selector of ["#jobs", "header .load"]) {
        const next = fresh.querySelector(selector);
        if (next) document.querySelector(selector)?.replaceWith(next);
      }
    } finally {
      document.documentElement.style.visibility = "";
    }
  });
}
