export function outer(rows: number[]): number {
  let n = 0
  function inner(v: number): void {
    if (v > 0) {
      for (let i = 0; i < v; i++) {
        if (i % 2) {
          n += i
        }
      }
    }
  }
  if (rows.length) {
    rows.forEach((v) => {
      if (v) {
        inner(v)
      }
    })
  }
  return n
}
