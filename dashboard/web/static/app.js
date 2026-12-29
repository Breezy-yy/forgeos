"use strict";

function fmtKB(kb) {
  if (!kb) return "0 MB";
  if (kb >= 1024 * 1024) return (kb / (1024 * 1024)).toFixed(2) + " GB";
  if (kb >= 1024) return (kb / 1024).toFixed(1) + " GB";
  return Math.round(kb) + " MB";
}

function setText(id, text) {
  const el = document.getElementById(id);
  if (el) el.textContent = text;
}

function tempText(v) {
  return v == null ? "—" : Number(v).toFixed(0) + "°C";
}

async function poll() {
  try {
    const res = await fetch("/api/stats", { credentials: "same-origin" });
    if (res.status === 401) { location.href = "/login"; return; }
    if (!res.ok) return;
    const s = await res.json();

    setText("cpu-value", s.cpu_percent == null ? "—" : Number(s.cpu_percent).toFixed(0) + "%");
    setText("gpu-value", s.gpu_percent == null ? "—" : Number(s.gpu_percent).toFixed(0) + "%");
    setText("ram-value", fmtKB(s.mem_used_kb || 0) + " / " + fmtKB(s.mem_total_kb || 0));
    setText("temp-value", tempText(s.cpu_temp_c));
    setText("gpu-temp-value", tempText(s.gpu_temp_c));
  } catch (e) {
    /* keep last values on transient errors */
  }
}

poll();
setInterval(poll, 1000);

document.querySelectorAll("[data-combo]").forEach((btn) => {
  btn.addEventListener("click", async () => {
    btn.classList.add("pressed");
    try {
      await fetch("/api/key", {
        method: "POST",
        credentials: "same-origin",
        headers: { "Content-Type": "application/x-www-form-urlencoded" },
        body: "combo=" + encodeURIComponent(btn.dataset.combo),
      });
    } catch (e) {
      /* ignore */
    }
    setTimeout(() => btn.classList.remove("pressed"), 180);
  });
});

function closeVNC() {
  const frame = document.getElementById("vnc-frame");
  if (frame) {
    try { frame.contentWindow.location.replace("about:blank"); } catch (e) {}
    frame.src = "about:blank";
  }
}
window.addEventListener("pagehide", closeVNC);
window.addEventListener("beforeunload", closeVNC);
