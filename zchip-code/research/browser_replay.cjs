// Run with Node.js 22+ from any directory. No packages or network needed.
"use strict";
const assert = require("node:assert/strict");
const lab = require("../../docs/recovery.js");
const expected = require("../results/browser-fixture.json");
async function main() {
  const names = Object.keys(lab.patterns);
  assert.equal(names.length, expected.scenarios.length);
  for (const name of names) {
    const oracle = expected.scenarios.find(s => s.blocks.join() === lab.patterns[name][0].join());
    assert.ok(oracle);
    const r = await lab.experiment(name);
    assert.equal(r.original, expected.model_sha256);
    assert.equal(r.record, expected.sidecar_sha256);
    assert.equal(r.sideBytes, expected.sidecar_bytes);
    assert.deepEqual(r.losses, oracle.blocks);
    assert.equal(r.damaged, oracle.damaged_sha256);
    assert.equal(r.blocked, oracle.blocked_lanes);
    assert.equal(r.restored, oracle.restored_sha256 ?? null);
    console.log(name, r.losses, r.blocked ? "refused" : "exact");
  }
  const data=lab.sample(), s=await lab.protect(data);
  assert.deepEqual((await lab.restore(data,s)).losses, []);
  s[96]^=1;
  await assert.rejects(lab.restore(data,s),/mismatch/);
  data[0]^=1;
  await assert.rejects(lab.protect(data),/reference/);
  console.log("PASS all four CLI comparisons, clean scan and two damaged baselines");
}
main().catch(e=>{console.error(e);process.exitCode=1;});
