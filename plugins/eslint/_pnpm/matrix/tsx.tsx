export function A(): unknown {
  return <div>hello</div>;
}
import { useEffect, useState } from "react";
import type { ReactNode } from "react";
export function B({ items }: { items: string[] }): ReactNode {
  const [n, setN] = useState(0);
  useEffect(() => { setN(items.length); }, [items]);
  return <ul onClick={() => setN(n + 1)}>{items.map((i) => <li key={i}><img src="a" /></li>)}</ul>;
}
