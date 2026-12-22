const path = require("node:path");

function add(a, b) {
  return path.join(a, b);
}
class Box {
  constructor(first) {
    this.first = first;
  }
  twice() {
    return add(this.first, this.first);
  }
}
module.exports = { add, Box };
