// Upstream release formats. Discovery has no access to the active installation.
const {execFileSync} = require('node:child_process')
const {isDeepStrictEqual}=require('node:util')
const {basename} = require('node:path')
const arch = process.arch === 'x64' ? 'amd64' : process.arch
const platform = process.platform + '/' + arch
const mac = process.platform === 'darwin'
const numeric = /^(?:0|[1-9]\d*)(?:\.(?:0|[1-9]\d*)){1,3}$/
function compare(a, b) {
  const x = a.split('.').map(Number), y = b.split('.').map(Number)
  for (let i = 0; i < Math.max(x.length, y.length); i++) {
    const diff = (x[i] || 0) - (y[i] || 0)
    if (diff) return diff
  }
  return 0
}
function stableRelease(x) {
  return !x.draft && !x.prerelease && typeof x.version==='string' &&
    numeric.test(x.version) && x.version.split('.').every(n=>Number.isSafeInteger(Number(n)))
}
function newest(list) {
  const stable=list.filter(stableRelease)
  const [first]=stable.sort((a,b)=>compare(b.version,a.version))
  if (!first) throw Error('unavailable: no stable release')
  if (stable.some(x=>!compare(first.version,x.version) && !isDeepStrictEqual(first,x)))
    throw Error('unverified: conflicting metadata for '+first.version)
  return first
}
async function fetchURL(url,options={}) {
  if (!url.startsWith('https://')) throw Error('unverified: require HTTPS')
  const response = await fetch(url, {...options,signal:AbortSignal.timeout(60000), cache:'no-store'})
  if (!response.ok) throw Error('unavailable: HTTP ' + response.status + ' from ' + url)
  if (!response.url.startsWith('https://')) throw Error('unverified: insecure redirect')
  return response
}
async function json(url) { return (await fetchURL(url)).json() }
const trim = v => v.replace(/^(?:go|v)/,'')
// Share the exact release observation across the engine and CLI. Cache only
// within this invocation, including a rejected promise if discovery failed.
const github = new Map()
async function githubPages(url) {
  const pages = []
  let next=url+'?per_page=100'
  while (next) {
    const response=await fetchURL(next)
    pages.push(...await response.json())
    next=url.endsWith('/tags') ? undefined : response.headers.get('link')?.match(/<([^>]+)>; rel="next"/)?.[1]
  }
  return pages
}
async function upstream(name, item) {
  let url = item.source
  if (url.includes('api.github.com')) {
    // The latest endpoint alone can point at an older maintenance branch.
    if (!github.has(url)) github.set(url,githubPages(url))
    const pages=await github.get(url)
    const stable = pages.filter(x => !x.draft && !x.prerelease)
    const releases=stable.map(x => ({version:trim(x.tag_name || x.name),assets:x.assets}))
    if (name==='engine') {
      const release=newest(releases)
      const response=await fetchURL(item.manifest+release.version,{
        method:'HEAD',headers:{Accept:'application/vnd.oci.image.index.v1+json, application/vnd.docker.distribution.manifest.list.v2+json'}
      })
      release.digest=response.headers.get('docker-content-digest')
    }
    return releases
  }
  if (name === 'xstate' || name === 'npm') {
    const {versions} = await json(url)
    return Object.entries(versions).filter(([,d]) => !d.deprecated)
      .map(([version,d]) => ({version,dist:d.dist}))
  }
  if (name === 'java') {
    const feature = (await json(url)).most_recent_feature_release
    const cpu = arch === 'arm64' ? 'aarch64' : 'x64'
    const list = await json('https://api.adoptium.net/v3/assets/latest/' + feature +
      '/hotspot?architecture=' + cpu + '&image_type=jdk&os=' + (mac?'mac':'linux'))
    return list.filter(r => r.release_name.startsWith('jdk-' + feature + '.') || r.release_name.startsWith('jdk-' + feature + '+'))
      .map(r => ({version:r.version.openjdk_version.split('+')[0].replace(/^(\d+)$/,'$1.0.0')}))
  }
  if (name === 'chrome') {
    const os = mac ? (arch === 'arm64' ? 'mac_arm64' : 'mac') : 'linux'
    return (await json(url.replace('{platform}',os))).versions
  }
  if (name === 'go') return (await json(url)).filter(r => r.stable)
    .map(r => ({version:trim(r.version), supported:r.files.some(f => f.os+'/'+f.arch===platform)}))
  if (name === 'node') {
    const prefix = (mac ? 'osx' : 'linux') + '-' + process.arch
    return (await json(url)).map(r => ({version:trim(r.version), supported:r.files.some(f => f===prefix || f.startsWith(prefix+'-'))}))
  }
  if (name === 'tar') {
    const gnu=execFileSync('tar',['--version'],{encoding:'utf8'}).includes('GNU tar')
    const html=await (await fetchURL(gnu?item.gnu:url)).text()
    const pattern=gnu ? /href="tar-([0-9.]+)\.tar\.gz"/g : /href="\.\/libarchive-([0-9.]+)\.tar\.gz"/g
    return [...html.matchAll(pattern)].map(m=>({version:m[1]}))
  }
  if (name === 'make') {
    const html = await (await fetchURL(url)).text()
    return [...html.matchAll(/href="make-([0-9.]+)\.tar\.gz"/g)].map(m => ({version:m[1]}))
  }
  if (item.kind === 'module') {
    return (await (await fetchURL(url)).text()).trim().split(/\s+/).map(v => ({version:trim(v)}))
  }
  if (item.kind === 'image') {
    const results=[]
    while (url) {
      const page=await json(url)
      results.push(...page.results)
      url=page.next
    }
    return results.filter(r => r.name.endsWith(item.variant))
      .map(r => ({version:r.name.slice(0,r.name.length-item.variant.length),digest:r.digest,
        supported:r.images.some(i => i.os==='linux' && i.architecture===arch)}))
  }
  throw Error('unavailable: no release adapter for '+name)
}

function asset(release, filename) {
  const a = release.assets?.find(a => a.name===filename)
  if (!a) throw Error('unavailable: missing platform or asset '+filename)
  if (!/^sha256:[a-f0-9]{64}$/.test(a.digest)) throw Error('unverified: upstream has no SHA-256 for '+filename)
  return {url:a.browser_download_url,sha256:a.digest.slice(7)}
}
function candidate(name,item,release) {
  const {version} = release
  const next = {...item,version}
  if (item.minimum && compare(version,item.minimum)<0 ||
      item.before && compare(version,item.before)>=0) throw Error('incompatible: outside the supported range')
  switch(item.kind) {
    case 'binary': {
      next.assets = {}
      for (const target of Object.keys(item.assets))
        next.assets[target] = asset(release,basename(name)+'_'+version+'_'+target.replace('/','_')+'.tar.gz')
      break
    }
    case 'jar':
      {
        const pattern=name==='tla2tools' ? /^tla2tools(?:[-.]v?[0-9.]+)?\.jar$/ : /^org\.alloytools\.alloy\.dist(?:[-.]v?[0-9.]+)?\.jar$/
        const matches=release.assets?.filter(a=>pattern.test(a.name))
        if (matches?.length!==1) throw Error('unavailable: missing or ambiguous '+name+' jar')
        Object.assign(next,asset(release,matches[0].name))
      }
      break
    case 'npm':
      next.url = release.dist.tarball
      next.integrity = release.dist.integrity
      break
    case 'module': {
      // Go module major versions >=2 are separate import paths.
      const major = Number(version.split('.')[0])
      next.module = item.module.replace(/\/v\d+$/,'') + (major>=2?'/v'+major:'')
      const info=JSON.parse(execFileSync('go',['mod','download','-json',next.module+'@v'+version],{encoding:'utf8'}))
      if (info.Path!==next.module || info.Version!=='v'+version || !info.Sum) throw Error('unverified: Go sum unavailable')
      next.sum=info.Sum
      break
    }
    default: throw Error('incompatible: requires external validation')
  }
  return next
}

// Match chromePath in examples/crm/e2e/browser_test.go, including refusal
// when an explicit path is missing. Read app metadata without starting a GUI.
function browserVersion(run) {
  const fs=require('node:fs')
  const path=require('node:path')
  const app='/Applications/Google Chrome.app/Contents/MacOS/Google Chrome'
  const override=process.env.CRM_CHROME
  const paths=override ? [fs.realpathSync(override)] :
    mac && fs.existsSync(app) ? [app] : ['chromium','google-chrome']
  for (const exe of paths) {
    if (mac && exe.includes('.app/Contents/MacOS/')) {
      const plist=path.resolve(path.dirname(exe),'..','Info.plist')
      const property=key=>run('/usr/libexec/PlistBuddy','-c','Print '+key,plist).trim()
      if (property('CFBundleExecutable')!==basename(exe) ||
          !/^(Google Chrome|Chromium)( |$)/.test(basename(exe))) return 'unavailable'
      return property('CFBundleShortVersionString')
    }
    try {
      return run(exe,'--version').match(/^(?:Google Chrome|Chromium) (\d+(?:\.\d+)+)/)[1]
    } catch (err) {
      if (err.code!=='ENOENT') throw err
    }
  }
  return 'unavailable'
}

function installed(name, item, dir) {
  try {
    const run = (exe,...args) => execFileSync(exe,args,{encoding:'utf8',stdio:['ignore','pipe','pipe']})
    if (item.kind === 'jar') {
      const {readFileSync} = require('node:fs')
      const digest = require('node:crypto').createHash('sha256').update(readFileSync(dir+'/jars/'+name+'.jar')).digest('hex')
      return digest===item.sha256 ? item.version : 'unverified'
    }
    if (item.kind === 'binary') return run(dir+'/'+name,'--version').match(/\d+(?:\.\d+)+/)[0]
    if (item.kind === 'npm') return require(dir+'/xstate/node_modules/xstate/package.json').version
    if (item.kind === 'module') {
      const meta=run('go','version','-m',dir+'/'+name)
      return meta.includes(['mod',item.module,'v'+item.version,item.sum].join('\t')) ? item.version : 'unverified'
    }
    if (item.kind === 'image') return 'external'
    if (name==='chrome') return browserVersion(run)
    const arg = ['go','dagger','bd'].includes(name)?'version':'--version'
    return run(name,arg).match(/\d+(?:\.\d+)+/)[0]
  } catch { return 'unavailable' }
}
module.exports={compare, stableRelease, newest, upstream, candidate, installed, fetchURL, platform}
