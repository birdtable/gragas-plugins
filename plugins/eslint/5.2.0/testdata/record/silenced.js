// eslint-disable-next-line no-var -- gragas waiver w-1
var a = 1;
// eslint-disable-next-line no-var
var b = 2;
// eslint-disable-next-line no-restricted-syntax -- gragas waiver w-2
for (const key in { a, b }) key;
