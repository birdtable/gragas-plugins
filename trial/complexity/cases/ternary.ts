export function sign(n: number, m: number): number {
  return n > 0 ? (m > 0 ? 1 : 2) : n < 0 ? (m < 0 ? 3 : 4) : 0
}
