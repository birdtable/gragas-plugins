declare namespace JSX { interface IntrinsicElements { a: {}; p: {} } }
export declare let n: number;
export const one = <p><a /></p>; // @ts-ignore
n = "x";
export const two = <p>words</p>; // @ts-ignore
n = "x";
n = "x";
