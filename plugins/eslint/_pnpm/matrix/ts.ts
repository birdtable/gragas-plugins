import path from "node:path";
export const a: string = path.join("a", "b");
import { Stats } from "node:fs";
export interface I<T = unknown> { a: T; f(): void }
export type U = I<string> | null;
export enum E { A, B }
export const s: Stats | undefined = undefined;
export class D<T> implements I<T> { constructor(public readonly a: T) {} f(): void { const v = this.a!; if (v) { return; } } }
export async function g(x?: number): Promise<any> { return (x as number) ?? 0; }
declare module "m" { export const q: import("node:fs").Stats; }
export namespace N { export const z = 1; }
