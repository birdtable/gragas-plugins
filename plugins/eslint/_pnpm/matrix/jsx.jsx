export function A() {
  return <div>hello</div>;
}
import React, { useEffect, useState } from "react";
import { z } from "zod";
import { useQuery } from "@tanstack/react-query";
export const s = z.object({ a: z.string() });
export function B({ items }) {
  const [n, setN] = useState(0);
  useEffect(() => { setN(items.length); }, [items]);
  const q = useQuery({ queryKey: ["k"], queryFn: () => n });
  return <ul onClick={() => setN(n + 1)}>{items.map((i) => <li key={i}><img src="a" /><a href="#">{q.data}</a></li>)}</ul>;
}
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
