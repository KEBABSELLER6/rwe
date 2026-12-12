const log = document.getElementById("log");

if (log) {
  const source = new EventSource(log.dataset.src);
  let pending = [];

  const flush = () => {
    const atBottom = window.innerHeight + window.scrollY >= document.body.scrollHeight - 40;
    log.append(pending.join(""));
    pending = [];
    if (atBottom) window.scrollTo(0, document.body.scrollHeight);
  };

  source.onmessage = (event) => {
    if (pending.length === 0) requestAnimationFrame(flush);
    pending.push(event.data + "\n");
  };

  source.addEventListener("done", () => {
    source.close();
    if ("live" in log.dataset) location.reload();
  });

  source.onerror = () => {
    source.close();
    const note = document.createElement("span");
    note.className = "muted";
    note.textContent = "log stream lost, reload to retry\n";
    log.append(note);
  };
}
