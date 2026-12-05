// Reads test input as JSON from stdin, runs web/static/passgen.js and
// prints the results as JSON. Used by TestJSParity.
"use strict";
const fs = require("fs");
const path = require("path");
const PassGen = require(path.resolve(__dirname, "../../../web/static/passgen.js"));

const input = JSON.parse(fs.readFileSync(0, "utf8"));
const out = { cases: [], durations: [] };
for (const c of input.cases) {
  const words = input.lists[c.lang];
  const r = { codes: [], listSize: 0, bits: 0, phrases: [] };
  try {
    const a = PassGen.analyze(words, c.opts, input.cfg);
    r.listSize = a.listSize;
    r.bits = a.bits;
    r.phrases = PassGen.generate(words, c.opts, input.cfg);
  } catch (e) {
    if (!(e instanceof PassGen.PassGenError)) throw e;
    r.codes = e.codes;
  }
  out.cases.push(r);
}
for (const s of input.durations) out.durations.push(PassGen.formatDuration(s, input.cfg.messages));
process.stdout.write(JSON.stringify(out));
