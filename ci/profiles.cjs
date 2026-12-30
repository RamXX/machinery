// Groups are additive. Keep the full lock for the CLI build and write back
// only the unfiltered manifest, never a projection of the selected tools.
function profiles(lock, request='core') {
  const groups=lock.profiles
  const expand=(name,names,parents=[])=>{
    if (!Object.hasOwn(groups,name) || !Array.isArray(groups[name]))
      throw Error('unknown tool profile '+JSON.stringify(name))
    if (parents.includes(name)) throw Error('cyclic tool profile '+name)
    for (const entry of groups[name]) {
      if (entry.startsWith('+')) expand(entry.slice(1),names,[...parents,name])
      else if (!Object.hasOwn(lock.tools,entry)) throw Error('missing tool '+entry+' in '+name)
      else names.add(entry)
    }
  }
  const all=new Set()
  for (const name of Object.keys(groups)) expand(name,all)
  for (const name of Object.keys(lock.tools)) {
    if (!all.has(name)) throw Error('tool has no profile: '+name)
  }
  const active=new Set()
  expand('core',active)
  for (const name of request.split(',')) {
    if (name==='all') {
      for (const tool of all) active.add(tool)
    } else expand(name,active)
  }
  function scope(manifest) {
    const entries=Object.entries(manifest.tools).filter(([name])=>active.has(name))
    return {manifest,tools:Object.fromEntries(entries)}
  }
  return {active,scope}
}
module.exports={profiles}
