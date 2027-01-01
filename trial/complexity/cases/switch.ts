export function day(n: number, late: boolean): string {
  switch (n) {
    case 1:
      return late ? 'a' : 'b'
    case 2:
      return 'c'
    default:
      return 'd'
  }
}
