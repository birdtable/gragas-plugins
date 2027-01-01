export function read(list: string[]): number {
  let n = 0
  outer: for (const s of list) {
    try {
      n += JSON.parse(s)
    } catch (e) {
      if (e instanceof SyntaxError) {
        continue outer
      }
      break outer
    }
  }
  return n
}
