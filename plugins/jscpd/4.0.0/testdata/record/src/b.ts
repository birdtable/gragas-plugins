export function total(items) {
  let total = 0;
  for (const item of items) {
    if (item.price > 0) {
      total += item.price * item.count;
    }
  }
  return total;
}
