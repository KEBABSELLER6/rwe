const log = document.getElementById("log");

if (log) {
  const count = document.getElementById("log-count");
  const wrap = document.getElementById("log-wrap");
  const follow = document.getElementById("log-follow");
  const filter = document.getElementById("log-filter");
  const source = new EventSource(log.dataset.src);
  let pending = [];
  let total = 0;

  const pressed = (button) => button.getAttribute("aria-pressed") === "true";
  const toggle = (button) => button.setAttribute("aria-pressed", String(!pressed(button)));
  const matches = (line) => line.textContent.includes(filter.value);

  const line = (text) => {
    const div = document.createElement("div");
    div.dataset.n = total + pending.length + 1;
    div.textContent = text;
    div.hidden = !matches(div);
    return div;
  };

  const flush = () => {
    const batch = document.createDocumentFragment();
    for (const div of pending) batch.append(div);
    log.append(batch);
    total += pending.length;
    pending = [];
    count.textContent = total === 1 ? "1 line" : `${total} lines`;
    if (pressed(follow)) window.scrollTo(0, document.body.scrollHeight);
  };

  follow.setAttribute("aria-pressed", String("live" in log.dataset));

  wrap.addEventListener("click", () => {
    toggle(wrap);
    log.classList.toggle("nowrap", !pressed(wrap));
  });

  follow.addEventListener("click", () => {
    toggle(follow);
    if (pressed(follow)) window.scrollTo(0, document.body.scrollHeight);
  });

  filter.addEventListener("input", () => {
    for (const div of log.querySelectorAll("[data-n]")) div.hidden = !matches(div);
  });

  document.addEventListener("keydown", (event) => {
    if (event.key !== "/" || event.target.closest("input, textarea")) return;
    event.preventDefault();
    filter.focus();
  });

  source.onmessage = (event) => {
    if (pending.length === 0) requestAnimationFrame(flush);
    pending.push(line(event.data));
  };

  source.addEventListener("done", () => {
    source.close();
    if ("live" in log.dataset) location.reload();
  });

  if (log.dataset.events) {
    const events = new EventSource(log.dataset.events);
    events.addEventListener("changed", async () => {
      const res = await fetch(log.dataset.job);
      if (!res.ok) return events.close();
      const job = await res.json();
      if (job.status !== "queued") {
        events.close();
        location.reload();
      }
    });
  }

  source.onerror = () => {
    source.close();
    const note = document.createElement("div");
    note.className = "muted";
    note.textContent = "log stream lost, reload to retry";
    log.append(note);
  };
}

for (const button of document.querySelectorAll("[data-copy]")) {
  if (!navigator.clipboard) continue;
  button.hidden = false;
  button.addEventListener("click", async () => {
    await navigator.clipboard.writeText(button.dataset.copy);
    button.textContent = "copied";
    setTimeout(() => (button.textContent = "copy id"), 1500);
  });
}

const jobs = document.getElementById("jobs");

if (jobs) {
  const swap = (fresh, selector) => {
    const now = document.querySelector(selector);
    const next = fresh.querySelector(selector);
    if (now && next) now.replaceWith(next);
  };

  let timer;
  let busy = false;
  let again = false;
  let live = true;

  const refresh = async () => {
    if (busy) {
      again = true;
      return;
    }
    busy = true;
    try {
      const res = await fetch(location.href);
      if (!res.ok || new URL(res.url).pathname !== location.pathname) {
        live = false;
        source.close();
        return;
      }
      const fresh = new DOMParser().parseFromString(await res.text(), "text/html");
      swap(fresh, "#jobs");
      swap(fresh, "header .load");
    } finally {
      busy = false;
      if (again && live) {
        again = false;
        schedule();
      }
    }
  };

  const schedule = () => {
    clearTimeout(timer);
    timer = setTimeout(refresh, 250);
  };

  const source = new EventSource(jobs.dataset.events);
  let opened = false;
  source.onopen = () => {
    if (opened) schedule();
    opened = true;
  };
  source.addEventListener("changed", schedule);
}
