// Publish only the observations of the run started here. There is no log import.
const fs = require('node:fs')
const {createHash} = require('node:crypto')
const {execFileSync, spawnSync} = require('node:child_process')
const dir = 'docs/assurance'
const report = dir + '/report.json'
const git = (...args) => execFileSync('git', args, {encoding:'utf8'}).trim()
const head = () => git('rev-parse', 'HEAD')
function requireThat(ok, message) {
  if (!ok) throw Error(message)
}

function badge(label, value, digest) {
  const left = 16 + label.length * 7
  const width = left + 16 + value.length * 7
  return `<svg xmlns="http://www.w3.org/2000/svg" width="${width}" height="22" role="img" aria-label="${label} ${value}">
  <metadata>report-sha256 ${digest}</metadata>
  <rect width="${width}" height="22" rx="4" fill="#076348"/>
  <path fill="#263445" d="M4 0H${left}V22H4Q0 22 0 18V4Q0 0 4 0Z"/>
  <g fill="white" font-family="monospace" font-size="11" text-anchor="middle">
    <text x="${left/2}" y="15">${label}</text>
    <text x="${(width+left)/2}" y="15">${value}</text>
  </g>
</svg>
`
}

function badges(r) {
  requireThat(r.version === 1 && /^[0-9a-f]{40}$/.test(r.commit) &&
    /^[0-9a-f]{64}$/.test(r.logSHA256) && /^go[0-9.]+$/.test(r.go) &&
    /^linux\/[a-z0-9]+$/.test(r.build) && /^[a-z0-9]+\/[a-z0-9]+$/.test(r.verify) &&
    [r.cli, r.crm, r.mutations].every(n => Number.isSafeInteger(n) && n > 0) &&
    r.killed === r.mutations, 'incomplete assurance report')
  const digest = createHash('sha256').update(JSON.stringify(r)).digest('hex')
  const short = r.commit.slice(0, 8)
  return {
    [dir + '/ci.svg']: badge('local CI', r.build + ' passed ' + short, digest),
    [dir + '/verify.svg']: badge('verified ' + short, r.verify + ' | ' + r.mutations + '/' + r.mutations + ' killed', digest),
  }
}

function check() {
  const r = JSON.parse(fs.readFileSync(report, 'utf8'))
  const expected = badges(r)
  git('merge-base', '--is-ancestor', r.commit, 'HEAD')
  const exclude = [report, ...Object.keys(expected)].map(path => ':(exclude)' + path)
  requireThat(!git('diff', '--name-only', r.commit, 'HEAD', '--', '.', ...exclude) &&
    !git('status', '--porcelain', '--untracked-files=all', '--', '.', ...exclude),
    'stale assurance report, run make assurance on a clean commit')
  for (const [file, svg] of Object.entries(expected)) {
    requireThat(fs.readFileSync(file, 'utf8') === svg, 'badge differs from report in ' + file)
  }
  console.log('Assurance snapshot matches ' + r.commit)
}

function run() {
  const commit = head()
  const clean = () => requireThat(head() === commit && !git('status', '--porcelain', '--untracked-files=all'),
    'assurance requires one clean commit')
  clean()
  execFileSync(process.execPath,['ci/tools.cjs','release'],{
    stdio:'inherit',env:{...process.env,MACHINERY_PROFILES:'native,ci,crm'}
  })
  const log = '.bin/assurance-' + commit + '-' + process.pid + '.log'
  fs.mkdirSync('.bin', {recursive:true})
  const env = {...process.env}
  for (const key of ['MAKEFLAGS','MFLAGS','MAKEOVERRIDES','GOFLAGS','MACHINERY_ONLY']) delete env[key]
  const fd = fs.openSync(log, 'wx', 0o600)
  try {
    for (const target of ['ci', 'verify']) {
      console.log('Running make ' + target + ', see ' + log)
      const result = spawnSync('make', [target], {env, stdio:['ignore', fd, fd]})
      requireThat(result.status === 0, target + ' failed, see ' + log)
    }
  } finally {
    fs.closeSync(fd)
  }
  clean()
  const data = fs.readFileSync(log)
  const text = data.toString()
  const linux = text.match(/^go version (go[0-9.]+) (linux\/[a-z0-9]+)$/m)
  const native = execFileSync('go', ['version'], {encoding:'utf8'}).trim().split(' ')
  const counts = [...text.matchAll(/^checked: (\d+) obligations, \1 proven, 0 partial, 0 owed, [1-9]\d* receipts$/gm)]
  const probe = text.match(/^checked: (\d+) mutations, (\d+) killed, 0 survived$/m)
  const landing = text.match(/^landing: passed at ([0-9a-f]{7,40}) /m)
  requireThat(linux && linux[1] === native[2] && counts.length === 2 && probe &&
    landing && commit.startsWith(landing[1]), 'missing or inconsistent verification results in ' + log)
  const r = {version:1, commit, go:native[2], build:linux[2], verify:native[3],
    cli:+counts[0][1], crm:+counts[1][1], mutations:+probe[1], killed:+probe[2],
    logSHA256:createHash('sha256').update(data).digest('hex')}
  const files = badges(r)
  fs.mkdirSync(dir, {recursive:true})
  for (const [path, svg] of Object.entries(files)) fs.writeFileSync(path, svg)
  fs.writeFileSync(report, JSON.stringify(r, null, 2) + '\n')
  check()
}

try {
  if (process.argv[2] === 'run') run()
  else if (process.argv[2] === 'check') check()
  else throw Error('expected run or check')
} catch (err) {
  console.error(err.message)
  process.exitCode = 1
}
