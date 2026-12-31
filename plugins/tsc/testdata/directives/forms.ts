export declare let n: number;
// @ts-ignore
n = "x";
n = "x";
// @ts-expect-error: why

// more words
n = "x";
///@ts-ignoreXYZ
n = "x";
// @TS-IGNORE
n = "x";
// words @ts-ignore
n = "x";
/* @ts-ignore */
n = "x";
/*
 * words
 * @ts-ignore */
n = "x";
/* @ts-ignore
 * words */
n = "x";
n = "x"; // @ts-ignore
n = "x";
n = "x";
// @ts-ignore
/* between */
n = "x";
// @ts-ignore
export function f() {
  n = "x";
}
const s = "// @ts-ignore";
n = "x";
const t = `
// @ts-ignore`; n = "x";
n = "x";
const u = `a${ { b: 1 }.b }
// @ts-ignore`; n = "x";
n = "x";
const r = /`/.test(s);
// @ts-ignore
n = "x";
const q = /\/\/ [/'] @ts-ignore/.test(s);
n = "x";
export const all = [s, t, u, r, q];
// @ts-ignore
