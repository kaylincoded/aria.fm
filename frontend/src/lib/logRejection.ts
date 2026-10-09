// Rejection handler for fire-and-forget backend reads. The UI keeps its last
// state either way; this makes the failure visible in the backend log (via
// devlog's console.warn bridge) instead of vanishing. Repeats of one label are
// muted for a minute so a poll during an outage logs once, not every tick.

const QUIET_MS = 60_000;
const lastLogged = new Map<string, number>();

export function logRejection(label: string): (err: unknown) => void {
  return (err) => {
    const now = Date.now();
    const prev = lastLogged.get(label);
    if (prev !== undefined && now - prev < QUIET_MS) return;
    lastLogged.set(label, now);
    console.warn(`${label} failed:`, err instanceof Error ? err.message : err);
  };
}

export function resetLogRejectionForTest(): void {
  lastLogged.clear();
}
