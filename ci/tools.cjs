// Repository tool manager. Only "update" can write the source lock.
const fs = require('node:fs')
const path = require('node:path')
const {compare,newest,upstream,candidate,installed,platform}=require('./releases.cjs')
const {managed,stage,activate,current,verifySet,setID,root,installModule}=require('./install.cjs')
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
  if (!data.releases || typeof data.releases!=='object') throw Error('unavailable: missing release metadata')
  return data.releases
}
async function discover(repo) {
  const rows = await Promise.all(Object.entries(lock.tools).map(async ([name,item])=>{
    const row={name,item,actual:installed(name,item,item.kind==='module'?root:current)}
    if (item.control) return {...row,status:row.actual===item.version?'control':'unverified'}
    try {
      const list=repo ? repo[name] : await upstream(name,item)
      if (!Array.isArray(list)) throw Error('unavailable: no release metadata')
      row.release=newest(list.filter(r=>!r.draft && !r.prerelease))
      if (row.release.supported===false) throw Error('unavailable: missing platform '+platform)
      const latest=row.release.version, selected=item.version||row.actual
      if (item.kind==='host' && selected==='unavailable') row.status='unavailable'
      else if (compare(selected,latest)>0) row.status='unverified: upstream behind selection'
      else if (compare(selected,latest)<0) row.status='outdated'
      else if (name==='engine' && !row.release.digest) row.status='unverified: release lacks image digest'
      else if (item.kind==='image' && row.release.digest!==item.digest)
        row.status='unverified: image digest changed'
      else if (managed(item) && row.actual!==item.version) row.status='unverified: installation differs'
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
    for (const [name,item] of Object.entries(lock.tools))
      if (item.kind==='module') installModule(name,item,root)
    return
  }
  const repo=catalog()
  if (mode==='check'||mode==='release') {
    const rows=await discover(repo)
    if (!fs.existsSync(current)||path.basename(fs.realpathSync(current))!==setID(lock))
      throw Error('unverified: run make tools-frozen')
    verifySet(fs.realpathSync(current))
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
    const offline=!!repo||mode==='offline'||mode==='replay'
    if (mode==='update') {
      const rows=await discover(repo)
      for (const {name,item,release,status} of rows) {
        if (item.kind==='host'||item.kind==='image'||item.control) continue
        if (status.startsWith('unverified: installation') || status==='current') continue
        if (status!=='outdated') {
          console.error(name+' retained: '+status)
          process.exitCode=1
          continue
        }
        try {
          if (offline && item.kind==='module') throw Error('offline/unknown: module resolution requires public source')
          const choice=candidate(name,item,release)
          const trial=structuredClone(next)
          trial.tools[name]=choice
          if (managed(choice)) await stage(file,trial,offline)
          else {
            const tmp=fs.mkdtempSync(path.join(root,'.ci-'))
            try { installModule(name,choice,tmp) }
            finally { fs.rmSync(tmp,{recursive:true,force:true}) }
          }
          next.tools[name]=choice
          console.log(name+' '+choice.version+' compatible')
        } catch(err) {
          console.error(name+' '+release.version+' incompatible, retaining '+item.version+': '+err.message)
          process.exitCode=1
        }
      }
    } else console.log('frozen selection: offline/unknown freshness')
    const dir=await stage(file,next,offline)
    activate(dir,file,next)
  } finally { fs.rmdirSync(mutex) }
}
execute().catch(e=>{console.error(e.message);process.exitCode=1})
