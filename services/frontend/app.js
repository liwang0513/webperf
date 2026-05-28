const form = document.querySelector("#site-form");
const siteInput = document.querySelector("#site-id");
const pagesBody = document.querySelector("#pages");
const trendEl = document.querySelector("#trend");
const experimentsEl = document.querySelector("#experiments");
const queueDepthEl = document.querySelector("#queue-depth");
const samplingRateEl = document.querySelector("#sampling-rate");
const experimentCountEl = document.querySelector("#experiment-count");
const sendEventButton = document.querySelector("#send-event");

const samplePages = ["/", "/pricing", "/checkout", "/docs", "/blog/platform"];

async function loadDashboard() {
  const siteId = siteInput.value.trim() || "acme";
  const response = await fetch(`/api/dashboard/${encodeURIComponent(siteId)}`);
  if (!response.ok) throw new Error("dashboard request failed");
  const data = await response.json();

  queueDepthEl.textContent = data.queue_depth;
  samplingRateEl.textContent = `${Math.round(data.config.sampling_rate * 100)}%`;
  experimentCountEl.textContent = data.config.active_experiments.length;

  pagesBody.innerHTML = data.top_pages.map((page) => `
    <tr>
      <td>${escapeHtml(page.page_url)}</td>
      <td>${page.event_count}</td>
      <td>${Math.round(page.p95_lcp_ms)} ms</td>
      <td>${formatTime(page.last_seen)}</td>
    </tr>
  `).join("") || `<tr><td colspan="4" class="empty">No events yet. Send one to start the worker.</td></tr>`;

  renderTrend(data.trend);
  renderExperiments(data.config.active_experiments);
}

function renderTrend(points) {
  if (!points.length) {
    trendEl.innerHTML = `<p class="empty">No trend samples yet.</p>`;
    return;
  }
  const max = Math.max(...points.map((point) => point.p95_lcp_ms), 1);
  trendEl.innerHTML = points.slice(-24).map((point) => {
    const height = Math.max(8, Math.round((point.p95_lcp_ms / max) * 120));
    return `<div class="bar" style="height:${height}px" title="${escapeHtml(point.page_url)} ${Math.round(point.p95_lcp_ms)} ms"></div>`;
  }).join("");
}

function renderExperiments(experiments) {
  experimentsEl.innerHTML = experiments.map((experiment) => `
    <article class="experiment">
      <strong>${escapeHtml(experiment.name)}</strong>
      <span>${experiment.variants.map(escapeHtml).join(" / ")}</span>
    </article>
  `).join("") || `<p class="empty">No active experiments.</p>`;
}

async function sendEvent() {
  const siteId = siteInput.value.trim() || "acme";
  const page = samplePages[Math.floor(Math.random() * samplePages.length)];
  const lcp = Math.round(900 + Math.random() * 2800);
  await fetch(`/api/events`, {
    method: "POST",
    headers: {"Content-Type": "application/json"},
    body: JSON.stringify({
      site_id: siteId,
      page_url: page,
      lcp_ms: lcp,
      timestamp: new Date().toISOString(),
      session_id: crypto.randomUUID(),
    }),
  });
  setTimeout(loadDashboard, 350);
}

function formatTime(value) {
  if (!value) return "-";
  return new Intl.DateTimeFormat(undefined, {hour: "2-digit", minute: "2-digit", second: "2-digit"}).format(new Date(value));
}

function escapeHtml(value) {
  return String(value).replace(/[&<>"']/g, (char) => ({
    "&": "&amp;",
    "<": "&lt;",
    ">": "&gt;",
    "\"": "&quot;",
    "'": "&#039;",
  }[char]));
}

form.addEventListener("submit", (event) => {
  event.preventDefault();
  loadDashboard().catch(console.error);
});
sendEventButton.addEventListener("click", () => sendEvent().catch(console.error));

loadDashboard().catch(console.error);
setInterval(() => loadDashboard().catch(console.error), 5000);

