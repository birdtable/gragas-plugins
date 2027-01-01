export function sort(rows: number[][], limit: number): number {
  let n = 0
  for (const row of rows) {
    if (row.length) {
      for (const v of row) {
        if (v > limit) {
          while (n < v) {
            if (n % 2) {
              n += 2
            } else if (n % 3) {
              n += 3
            } else {
              n += 1
            }
          }
        }
      }
    }
  }
  return n
}
