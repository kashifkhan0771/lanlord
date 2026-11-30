const $ = (id) => document.getElementById(id);

async function loadHealth() {
  try {
    const res = await fetch("/api/v1/health");
    if (!res.ok) throw new Error(res.statusText);
    const body = await res.json();
    $("status").textContent = "Running";
    $("dot").className = "dot ok";
    $("version").textContent = body.version;
  } catch {
    $("status").textContent = "Cannot reach Lanlord";
    $("dot").className = "dot bad";
  }
}

loadHealth();
