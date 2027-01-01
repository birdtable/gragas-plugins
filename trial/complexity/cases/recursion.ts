export function walk(n: number): number {
  if (n <= 0) {
    return 0
  }
  if (n % 2) {
    return walk(n - 1) + walk(n - 2)
  }
  return walk(n - 1)
}
