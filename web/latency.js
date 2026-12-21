function singleLine(s) {
  return !s.Net.USB.Name && !s.Net.USB.IP && !s.Config.Backup && !s.Owned;
}
function showGuard(s) {
  return !!s.Net.Guard && !(singleLine(s) && !s.Config.Auto && s.Net.Guard === "未找到可用的备用线路");
}

function latency(check) {
  const results = (check?.Results || []).filter((r) => !r.Problem && !r.Aux);
  return results.length
    ? Math.round(results.reduce((n, r) => n + r.MS, 0) / results.length)
    : null;
}

// Use individual healthy checks, not the two-minute peaks drawn in the menu.
function medianLatency(samples, key) {
  const times = samples
    .filter((r) => r.Kind === "巡检" && r[key].State === "ok")
    .map((r) => latency(r[key]))
    .filter((ms) => ms > 0)
    .sort((a, b) => a - b);
  const n = times.length;
  if (!n) return null;
  return Math.round(
    (times[Math.floor((n - 1) / 2)] + times[Math.floor(n / 2)]) / 2,
  );
}

function latencyBand(ms) {
  if (ms > 500) return "severe";
  if (ms > 200) return "slow";
  if (ms > 100) return "elevated";
  return "normal";
}
