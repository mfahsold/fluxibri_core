.pragma library
// Pure view-model over the gate /power JSON. No fetching here, so the
// parsing rules (and the fail-closed wording) are testable on their own:
// unknown is shown as unknown, never as zero or as a silent yes.
function parse(blob) {
  var d = (blob && blob.decision) || {};
  var energy = blob && blob.energy;
  var voice = blob && blob.voice;
  var stale = !!(blob && blob.error);
  var out = {
    ok: true,
    allowed: d.allowed === true,
    reason: d.reason || "",
    surplus: Math.round(d.surplus_w || 0),
    tier: d.tier || "?",
    model: d.model || "",
    jobClass: d.job_class || "interactive",
    ageS: blob ? Math.round(blob.age_s || 0) : 0,
    nextWindowS: blob && blob.next_window_s !== undefined ? blob.next_window_s : null,
    windowLenS: blob && blob.window_len_s !== undefined ? blob.window_len_s : null,
    stale: stale,
    budget: energy ? { used: energy.used_wh, total: energy.budget_wh, left: energy.remaining_wh } : null,
    voice: voice ? { allowed: voice.allowed === true, seconds: voice.seconds || 0, reason: voice.reason || "" } : null
  };
  if (out.allowed && out.nextWindowS !== null) out.nextWindowS = null; // allowed: nothing to wait for
  return out;
}
function shortLabel(m) {
  if (!m || !m.ok) return "gate?";
  if (m.stale) return "stale";
  return m.allowed ? m.tier : "no";
}
function windowText(m) {
  if (m.nextWindowS === null || m.nextWindowS === undefined) return "kein Fenster benannt";
  return "offen in " + Math.round(m.nextWindowS / 60) + " min";
}
function lenText(m) {
  if (m.windowLenS === null || m.windowLenS === undefined) return "Länge unbekannt";
  return "hält " + Math.round(m.windowLenS / 60) + " min";
}
function ledgerText(m) {
  if (!m.budget) return "kein Wh-Budget gesetzt";
  return m.budget.used.toFixed(2) + " / " + m.budget.total.toFixed(0) + " Wh heute";
}
