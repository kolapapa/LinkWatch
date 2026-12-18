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
