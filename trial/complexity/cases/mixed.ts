export function may(a: boolean, b: boolean, c: boolean, d: boolean, e: boolean): boolean {
  if (a && b && c || d && e || a && !(b || c) && d) {
    return true
  }
  return false
}
