// Repository tool manager. Only "update" can write the source lock.
const fs = require('node:fs')
const path = require('node:path')
const {compare,stableRelease,newest,upstream,candidate,installed,platform}=require('./releases.cjs')
const {ciPath,installCI,managed,stage,activate,current,verifySet,setID,root,installModule}=require('./install.cjs')
const [mode,arg,source]=process.argv.slice(2)
const file='internal/version/toolchain.json'
const lock=JSON.parse(fs.readFileSync(file,'utf8'))
if (lock.schema!==1) throw Error('unknown toolchain schema')

function catalog() {
  if (!arg) return
  if (arg!=='--catalog' || !['check','update'].includes(mode)) throw Error('unexpected option '+arg)
  const data=JSON.parse(fs.readFileSync(source,'utf8'))
  const age=Date.now()-Date.parse(data.observed)
  if (!Number.isFinite(age)||age<0||age>86400000) throw Error('offline/unknown: stale release metadata')
  if (data.platform!==platform) throw Error('unavailable: missing platform '+platform)
  console.log('local catalog, no online freshness claim')
  if (!data.releases || Array.isArray(data.releases) || typeof data.releases!=='object') throw Error('unavailable: missing release metadata')
  return data.releases
}
// Some older releases have no published digest. Never replace an existing
// verified pin on that basis, and never ignore a contradictory digest.
function changedArtifact(item,release) {
  if (item.kind==='image' && release.digest) return release.digest!==item.digest
  if (item.kind==='npm' && release.dist) return release.dist.integrity!==item.integrity
  if (!release.assets || !managed(item)) return false
  for (const spec of Object.values(item.assets||{jar:item})) {
    const matches=release.assets.filter(a=>a.name===path.basename(spec.url))
    if (matches.length!==1 || matches[0].digest && matches[0].digest!=='sha256:'+spec.sha256) return true
  }
  return false
}
async function discover(repo) {
  const rows = await Promise.all(Object.entries(lock.tools).map(async ([name,item])=>{
    const row={name,item,actual:installed(name,item,item.kind==='module'?ciPath(lock):current)}
    if (item.control) return {...row,status:row.actual===item.version?'control':'unverified'}
    try {
      const list=repo ? repo[name] : await upstream(name,item)
      if (!Array.isArray(list)) throw Error('unavailable: no release metadata')
      row.release=newest(list)
      // Check published identity independently of currency. A newer release
      // must not conceal contradictory metadata for the version we use.
      if (item.version) {
        const locked=list.filter(r=>stableRelease(r) && compare(r.version,item.version)===0)
        if (locked.length && changedArtifact(item,newest(locked)))
          throw Error('unverified: published artifact differs for '+item.version)
      }
      if (item.before && compare(row.release.version,item.before)>=0) {
        const eligible=list.filter(x=>stableRelease(x) && compare(x.version,item.before)<0 && compare(x.version,item.version)>0)
        if (eligible.length) row.compatible=newest(eligible)
      }
      if (row.release.supported===false) throw Error('unavailable: missing platform '+platform)
      const latest=row.release.version, selected=item.version||row.actual
      if (item.kind==='host' && selected==='unavailable') row.status='unavailable'
      else if (compare(selected,latest)>0) row.status='unverified: upstream behind selection'
      else if (compare(selected,latest)<0) row.status='outdated'
      else if (name==='engine' && !row.release.digest) row.status='unverified: release lacks image digest'
      else if (item.kind==='image' && row.release.digest!==item.digest)
        row.status='unverified: image digest changed'
      else if ((managed(item)||item.kind==='module') && row.actual!==item.version) row.status='unverified: installation differs'
      else row.status='current'
    } catch(err) { row.status=err.message.includes(':')?err.message:'offline/unknown: '+err.message }
    return row
  }))
  for (const r of rows) {
    console.log([r.name, r.status, 'installed='+r.actual, 'lock='+(r.item.version||'host'),
      'latest='+(r.release?.version||'unknown'),platform,r.item.source].join(' '))
  }
  return rows
}

async function execute() {
  if (mode==='image') {
    const item=lock.tools[arg]
    if (item?.kind!=='image'||!/^sha256:[a-f0-9]{64}$/.test(item.digest)) throw Error('unverified image '+arg)
    console.log(item.image+'@'+item.digest)
    return
  }
  if (mode==='ci-install') {
    installCI(lock)
    console.log(ciPath(lock))
    return
  }
  const repo=catalog()
  if (mode==='check'||mode==='release') {
    const rows=await discover(repo)
    if (!fs.existsSync(current)||path.basename(fs.realpathSync(current))!==setID(lock))
      throw Error('unverified: run make tools-frozen')
    verifySet(fs.realpathSync(current))
    if (fs.existsSync(ciPath(lock))) verifySet(ciPath(lock))
    if (rows.some(r=>!['current','control'].includes(r.status))) process.exitCode=1
    return
  }
  if (mode==='replay') {
    const expected=lock.replay
    if (platform!==expected.platform) throw Error('replay requires '+expected.platform)
    for (const [name,version] of Object.entries(expected.host)) {
      const actual=installed(name,lock.tools[name],root)
      if (actual!==version) throw Error('replay requires '+name+' '+version+', found '+actual)
    }
  }
  if (!['update','frozen','offline','replay'].includes(mode)) throw Error('use update, check, frozen or offline')
  fs.mkdirSync(root,{recursive:true})
  const mutex=path.join(root,'.tools-lock')
  fs.mkdirSync(mutex)
  try {
    if (fs.existsSync(current)) verifySet(fs.realpathSync(current))
    const next=structuredClone(lock)
    const offline=arg==='--catalog'||mode==='offline'||mode==='replay'
    if (mode==='update') {
      const rows=await discover(repo)
      for (const {name,item,release,compatible,status} of rows) {
        if (item.kind==='host'||item.kind==='image'||item.control) continue
        if (status.startsWith('unverified: installation') || status==='current') continue
        if (status!=='outdated') {
          console.error(name+' retained: '+status)
          process.exitCode=1
          continue
        }
        try {
          if (offline && item.kind==='module') throw Error('offline/unknown: module resolution requires public source')
          if (compatible) {
            console.error(name+' '+release.version+' incompatible: outside the supported range, testing '+compatible.version)
            process.exitCode=1
          }
          const choice=candidate(name,item,compatible||release)
          const trial=structuredClone(next)
          trial.tools[name]=choice
          if (managed(choice)) await stage(file,trial,offline,true)
          else {
            const tmp=fs.mkdtempSync(path.join(root,'.ci-'))
            try { installModule(name,choice,tmp) }
            finally { fs.rmSync(tmp,{recursive:true,force:true}) }
          }
          next.tools[name]=choice
          console.log(name+' '+choice.version+' compatible')
        } catch(err) {
          console.error(name+' '+(compatible||release).version+' incompatible, retaining '+item.version+': '+err.message)
          process.exitCode=1
        }
      }
    } else console.log('frozen selection: offline/unknown freshness')
    const dir=await stage(file,next,offline)
    activate(dir,file,next)
  } finally { fs.rmdirSync(mutex) }
}
execute().catch(e=>{console.error(e.message);process.exitCode=1})
