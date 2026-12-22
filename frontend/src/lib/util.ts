// Turn whatever a bound Go method threw into a readable message.
export function errText(e: unknown): string {
  if (!e) return 'Unknown error';
  if (typeof e === 'string') return e;
  const anyE = e as { message?: string; cause?: unknown };
  if (anyE.message) {
    // Wails wraps Go errors as JSON in the message.
    try {
      const parsed = JSON.parse(anyE.message);
      if (parsed?.message) return parsed.message;
    } catch {
      /* not JSON */
    }
    return anyE.message;
  }
  return String(e);
}

export function fmtMs(v: number): string {
  if (v < 0) return '*';
  if (v < 1) return '<1 ms';
  return `${v < 10 ? v.toFixed(1) : Math.round(v)} ms`;
}

export function signalClass(pct: number): string {
  if (pct >= 70) return 'ok';
  if (pct >= 40) return 'accent';
  return 'bad';
}
