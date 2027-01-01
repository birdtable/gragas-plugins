export function pick(a?: { b?: { c?: number } }, d?: number, e?: number): number {
  const f = a?.b?.c ?? d ?? e ?? 0
  const g = d || e || 1
  return f + g
}
