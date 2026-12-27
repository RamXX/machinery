// At the inventory revision, every automatic check must succeed. The real
// gate must still refuse a critical submission without independent review.
const {execFileSync, spawnSync} = require('node:child_process')
const assert = require('node:assert/strict')
const cli = '.bin/machinery'
const args = ['outcome', '--base', 'HEAD', '--all']
execFileSync(cli, [...args, '--record', 'build', '--actor', 'self-test'], {stdio:['ignore','ignore','inherit']})
const result = spawnSync(cli, [...args, '--gate', '--json'], {encoding:'utf8'})
assert.equal(result.status, 1, result.stderr || result.stdout)
const outcome = JSON.parse(result.stdout)
assert.equal(outcome.tier, 'critical')
assert.equal(outcome.review_required, true)
assert.equal(outcome.verdict, 'blocked')
assert.deepEqual(outcome.findings.filter(f => !f.includes(': warn ')), [
  'review: ERROR independent review required: supply --review with build, predict and verdict records'
])
console.log('Automatic checks passed. Critical acceptance blocked without independent review as expected.')
