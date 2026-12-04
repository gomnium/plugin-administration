export type Kind = 'link'|'group'|'heading'|'divider'
export interface Node { id:string; owner:string; parent?:string|null; kind:Kind; title:string; target:string; icon?:string; position:number; titleKey?:string }
export function flatten(nodes:Node[]) {
  const rows:{node:Node;depth:number}[]=[]
  function visit(parent:string|null,depth:number) {
    for(const node of nodes.filter(n=>(n.parent || null)===parent)) {
      rows.push({node,depth})
      if(node.kind==='group')visit(node.id,depth+1)
    }
  }
  visit(null,0)
  return rows
}
export function move(nodes:Node[],id:string,parent:string|null,before?:string) {
  const node=nodes.find(n=>n.id===id)
  if(!node || before===id)return nodes
  for(let next=parent;next;){
    const ancestor=nodes.find(n=>n.id===next)
    if(!ancestor || ancestor.kind!=='group' || ancestor.id===id)return nodes
    next=ancestor.parent || null
  }
  const rest=nodes.filter(n=>n.id!==id)
  const index=before ? rest.findIndex(n=>n.id===before && (n.parent||null)===parent) : rest.length
  if(index<0)return nodes
  return [...rest.slice(0,index),{...node,parent},...rest.slice(index)]
}
export function ordered(nodes:Node[]) {
  const positions=new Map<string,number>()
  return flatten(nodes).map(({node})=>{
    const key=node.parent || '',position=(positions.get(key) || 0)+10
    positions.set(key,position)
    return {...node,position}
  })
}
