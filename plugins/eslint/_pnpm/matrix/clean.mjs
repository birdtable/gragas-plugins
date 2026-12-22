import path from "node:path";

export function add(a, b) {
  return path.join(a, b);
}
export const twice = (a) => add(a, a);
export default class Box {
  #items = [];
  static empty = new Box();
  constructor(first) {
    if (first !== undefined) {
      this.#items.push(first);
    }
  }
  get size() {
    return this.#items.length;
  }
  set label(value) {
    this.name = value;
  }
  async load(id) {
    const found = await Promise.resolve(id);
    return found;
  }
}
