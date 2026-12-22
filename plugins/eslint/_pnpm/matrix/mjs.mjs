import path from "node:path";
export const a = path.join("a", "b");

export class C {
  #n = 0;
  async run(list) {
    for (const item of list) {
      switch (item) {
        case 1: { await Promise.resolve(item); break; }
        default: this.#n += 1;
      }
    }
    try { console.log(`${this.#n}`, /a+/u, typeof list, list?.length ?? 0); } catch (e) { throw new Error("x", { cause: e }); }
    return new Promise((r) => { r(); });
  }
}
export * from "./other.js";
export { sep } from "node:path";
export default function main(...args) { if (args.length > 0) { return import("./other.js"); } return null; }
describe("d", () => { it("t", () => { expect(1).toBe(1); }); test.skip("s", async () => {}); });
