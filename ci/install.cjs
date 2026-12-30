// Verified, immutable tool sets. The active symlink never points into staging.
const fs = require('node:fs')
const os = require('node:os')
const path = require('node:path')
const {createHash} = require('node:crypto')
const {spawnSync} = require('node:child_process')
const {platform,installed,fetchURL} = require('./releases.cjs')
const hash = (bytes,algo='sha256',encoding='hex') => createHash(algo).update(bytes).digest(encoding)
const managed = item => ['binary','jar','npm'].includes(item.kind)
const selected = lock => Object.entries(lock.tools).filter(([,item])=>managed(item))
const setID = lock => platform.replace('/','-')+'-'+hash(JSON.stringify(['managed-v2',selected(lock)]))
const root = path.resolve('.bin')
const current = path.join(root,'current')
const cache = path.join(root,'artifacts')
const mkdir = dir => fs.mkdirSync(dir,{recursive:true})
const remove = dir => fs.rmSync(dir,{recursive:true,force:true})
const read = name => JSON.parse(fs.readFileSync(name,'utf8'))
function run(args, opts={}, expected=0) {
  const p=spawnSync(args[0],args.slice(1),{encoding:'utf8',timeout:300000,...opts})
  if (p.status!==expected) throw Error(args.join(' ')+' failed: '+String(p.error || p.stderr || p.stdout).trim())
  return p.stdout
}

function verify(bytes, spec, name) {
  if (spec.integrity ? 'sha512-'+hash(bytes,'sha512','base64') !== spec.integrity :
    hash(bytes) !== spec.sha256) throw Error('unverified: '+name+' checksum mismatch')
}
async function artifact(name,item,offline) {
  const spec = item.assets ? item.assets[platform] : item
  if (!spec) throw Error('unavailable: '+name+' missing platform '+platform)
  const digest = spec.integrity || spec.sha256
  if (!/^(?:[0-9a-f]{64}|sha512-[a-zA-Z0-9+/]{86}==)$/.test(digest))
    throw Error('unverified: missing integrity for '+name)
  const target = path.join(cache,hash(digest))
  if (fs.existsSync(target)) {
    verify(fs.readFileSync(target),spec,name)
    return target
  }
  let data
  const mirror=process.env.MACHINERY_TOOLS_MIRROR
  if (mirror && item.kind==='jar') {
    const src = mirror.replace(/\/$/,'')+'/'+name+'.jar'
    if (src.startsWith('file://')) data=fs.readFileSync(new URL(src))
    else if (!offline) data=Buffer.from(await (await fetchURL(src)).arrayBuffer())
  } else if (item.kind==='jar' && fs.existsSync(path.join(root,'jars',name+'.jar'))) {
    const old=fs.readFileSync(path.join(root,'jars',name+'.jar'))
    if (hash(old)===digest) data=old
  }
  if (!data && offline) throw Error('offline/unknown: artifact missing for '+name)
  if (!data) data=Buffer.from(await (await fetchURL(spec.url)).arrayBuffer())
  verify(data,spec,name)
  mkdir(cache)
  fs.writeFileSync(target+'.tmp',data)
  fs.renameSync(target+'.tmp',target)
  return target
}

async function unpack(dir,lock,offline) {
  for (const [name,item] of selected(lock)) {
    const file=await artifact(name,item,offline)
    if (item.kind==='jar') {
      mkdir(path.join(dir,'jars'))
      fs.copyFileSync(file,path.join(dir,'jars',name+'.jar'))
    } else if (item.kind==='npm') {
      const dest=path.join(dir,'xstate/node_modules/xstate')
      mkdir(dest)
      run(['tar','-xzf',file,'-C',dest,'--strip-components=1'])
      const pkg=read(path.join(dest,'package.json'))
      if (pkg.name!=='xstate' || Object.keys(pkg.dependencies||{}).length)
        throw Error('incompatible: XState package shape or dependencies changed')
    } else {
      const dest=path.dirname(path.join(dir,name))
      mkdir(dest)
      run(['tar','-xzf',file,'-C',dest,path.basename(name)])
    }
    if (installed(name,item,dir)!==item.version) throw Error('unverified: '+name+' version mismatch')
  }
}

function fingerprint(dir) {
  const files=fs.readdirSync(dir,{recursive:true,withFileTypes:true})
    .filter(e=>!e.isDirectory()).map(e=>path.relative(dir,path.join(e.parentPath,e.name))).sort()
  return hash(JSON.stringify(files.map(file=>[file,hash(fs.readFileSync(path.join(dir,file)))])))
}
function verifySet(dir) {
  const expected=fs.readFileSync(dir+'.sha256','utf8')
  if (fingerprint(dir)!==expected) throw Error('unverified: installed tool set checksum mismatch, inspect '+dir)
}

// A larger set may satisfy a narrower check. Compare the exact inputs for
// each required tool, including checksums, without demanding unrelated pins.
function verifySelection(dir,lock) {
  verifySet(dir)
  const record=path.join(dir,'.managed.json')
  if (!fs.existsSync(record)) throw Error('unverified: run make tools-frozen')
  const entries=read(record)
  if (path.basename(dir)!==setID({tools:entries})) throw Error('unverified: installed set identity differs')
  for (const [name,item] of selected(lock)) {
    if (JSON.stringify(item)!==JSON.stringify(entries[name]))
      throw Error('unverified: run make tools-frozen for '+name)
  }
}

function smoke(dir,file,lock,offline) {
  const tmp=fs.mkdtempSync(path.join(os.tmpdir(),'machinery-tools-'))
  try {
    const overlay=path.join(tmp,'overlay.json')
    const pins=path.join(tmp,'toolchain.json')
    fs.writeFileSync(pins,JSON.stringify(lock.manifest))
    fs.writeFileSync(overlay,JSON.stringify({Replace:{[path.resolve(file)]:pins}}))
    const env={...process.env,MACHINERY_TOOLS:dir,PATH:[tmp,dir,path.resolve('e2e/testdata/bin'),process.env.PATH].join(path.delimiter),
      GOTOOLCHAIN:'local',GOWORK:'off'}
    if (offline) env.GOPROXY='off'
    run(['go','build','-overlay',overlay,'-o',path.join(tmp,'machinery'),'./cmd/machinery'],{env})
    const cwd=path.join(tmp,'shop')
    const fixture=name=>fs.cpSync('e2e/testdata/fixtures/'+name,cwd,{recursive:true})
    fixture('shop')
    if (lock.tools.alloy) fixture('shop-formal')
    if (lock.tools.xstate) fs.appendFileSync(path.join(cwd,'machinery.yaml'),'\ntools: {xstate: true}\n')
    Object.assign(env,{HOME:tmp,GIT_CONFIG_GLOBAL:'/dev/null',GIT_CONFIG_NOSYSTEM:'1',
      GIT_AUTHOR_NAME:'Compatibility',GIT_AUTHOR_EMAIL:'test@example.invalid',
      GIT_COMMITTER_NAME:'Compatibility',GIT_COMMITTER_EMAIL:'test@example.invalid'})
    const call=(...args)=>run(args,{cwd,env})
    if (lock.tools.alloy) call('shopformal')
    else call('machinery','gen')
    call('machinery','lint','--stage','model')
    if (lock.tools.xstate) call('machinery','lint','--stage','xstate')
    if (lock.tools.alloy) {
      call('machinery','formal','tools','--check')
      call('machinery','formal','baseline')
      call('machinery','formal','check')
    }
    if (lock.tools.nd) {
      const tracker=path.join(tmp,'tracker')
      mkdir(tracker)
      run(['git','init','-q','-b','main'],{cwd:tracker,env})
      run([path.join(dir,'nd'),'init','--prefix','sample','--author','Fixture Author'],{cwd:tracker,env})
      JSON.parse(run([path.join(dir,'nd'),'list','--all','--json'],{cwd:tracker,env}))
    }
  } finally { remove(tmp) }
}

async function stage(file,lock,offline,trial=false) {
  const id=setID(lock)
  const sets=path.join(root,'sets')
  mkdir(sets)
  const dir=path.join(sets,id)
  if (fs.existsSync(dir)) {
    verifySelection(dir,lock)
    if (trial) smoke(dir,file,lock,offline)
    return dir
  }
  const tmp=fs.mkdtempSync(path.join(sets,'.staging-'))
  try {
    await unpack(tmp,lock,offline)
    smoke(tmp,file,lock,offline)
    fs.writeFileSync(path.join(tmp,'.managed.json'),JSON.stringify(Object.fromEntries(selected(lock))))
    fs.writeFileSync(dir+'.sha256',fingerprint(tmp))
    fs.renameSync(tmp,dir)
    return dir
  } finally { remove(tmp) }
}

function activate(dir,file,lock) {
  const before=fs.readFileSync(file,'utf8')
  const after=JSON.stringify(lock)===JSON.stringify(JSON.parse(before)) ? before : JSON.stringify(lock,null,2)+'\n'
  const tmp=path.join(root,'.select-'+process.pid)
  const next=file+'.tmp'
  try {
    fs.symlinkSync(path.relative(root,dir),tmp)
    if (before!==after) {
      fs.writeFileSync(next,after)
      fs.renameSync(next,file)
    }
    try { fs.renameSync(tmp,current) }
    catch(err) {
      if (before!==after) {
        fs.writeFileSync(next,before)
        fs.renameSync(next,file)
      }
      throw err
    }
  } finally {
    fs.rmSync(tmp,{force:true})
    fs.rmSync(next,{force:true})
  }
  console.log('selected '+path.relative(process.cwd(),dir))
}

function ciPath(lock) {
  const modules=Object.entries(lock.tools).filter(([,item])=>item.kind==='module')
  return path.join(root,'ci-tools',platform.replace('/','-')+'-'+hash(JSON.stringify(modules)))
}

function installCI(lock) {
  const dir=ciPath(lock)
  if (fs.existsSync(dir)) {
    verifySet(dir)
    return
  }
  mkdir(path.dirname(dir))
  const tmp=fs.mkdtempSync(path.join(path.dirname(dir),'.build-'))
  try {
    for (const [name,item] of Object.entries(lock.tools))
      if (item.kind==='module') installModule(name,item,tmp)
    fs.writeFileSync(dir+'.sha256',fingerprint(tmp))
    fs.renameSync(tmp,dir)
  } finally { remove(tmp) }
}

function installModule(name,item,dest) {
  const env={...process.env,GOBIN:dest,GOTOOLCHAIN:'local'}
  const mod=item.module+'@v'+item.version
  const info=JSON.parse(run(['go','mod','download','-json',mod],{env}))
  if (info.Sum!==item.sum) throw Error('unverified: '+name+' module checksum mismatch')
  run(['go','install',item.module+item.cmd+'@v'+item.version],{env})
  const meta=run(['go','version','-m',path.join(dest,name)])
  if (!meta.includes(['mod',item.module,'v'+item.version,item.sum].join('\t')))
    throw Error('unverified: '+name+' build metadata mismatch')
}
module.exports={ciPath,installCI,managed, stage, activate, current, verifySet, verifySelection, root, installModule}
