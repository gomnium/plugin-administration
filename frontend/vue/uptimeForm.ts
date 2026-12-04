export const blank=()=>({ID:'',Name:'',Kind:'ping',Target:'',User:'',Password:'',Database:'',Query:'',HostKey:'',Method:'GET',ContentType:'',Body:'',Heartbeat:60,IdleInterval:0,Timeout:10,Retries:3,Folders:[] as {Path:string;MaxFiles:number|null;MaxAgeMinutes:number|null}[]})
export type Check=ReturnType<typeof blank>

export function fieldErrors(c:Check, host:string, port:number|null, checks:Check[]) {
  const errors:Record<string,string>={}
  function range(field:string,value:unknown,min:number,max:number){
    if(typeof value!=='number' || !Number.isInteger(value) || value<min || value>max)
      errors[field]=`Enter a whole number from ${min} to ${max}.`
  }
  if(!c.Name.trim()) errors.Name='Enter a name.'
  else if(checks.some(x=>x.ID!==c.ID && x.Name===c.Name)) errors.Name='This name is already in use.'
  const database=['mysql','mariadb','postgresql','sqlserver'].includes(c.Kind)
  const web=['http','https'].includes(c.Kind)
  if(web){
    try{
      const url=new URL(c.Target)
      if(!c.Target.startsWith(c.Kind+'://') || /[\s\\]/.test(c.Target) || !url.hostname || url.username || url.password)throw Error()
    }catch{errors.Target=`Enter a complete URL starting with ${c.Kind}://, for example ${c.Kind}://example.com.`}
    if(c.ContentType==='application/json' && c.Body){
      try{JSON.parse(c.Body)}catch{errors.Body='Enter valid JSON.'}
    }
  }else{
    const address=c.Kind==='ping'?c.Target:host
    if(!address || /^-|[\s/]/.test(address)) errors[c.Kind==='ping'?'Target':'host']='Enter a hostname or IP address.'
    if(c.Kind!=='ping') range('port',port,1,65535)
  }
  if(database || c.Kind==='sftp'){
    if(!c.User.trim()) errors.User='Enter a username.'
    if(database && !c.Database.trim()) errors.Database='Enter a database name.'
    if(database && c.Query && !/^SELECT +(?:[0-9]+|COUNT\(\*\) +FROM +[a-z_][a-z0-9_]*(?:\.[a-z_][a-z0-9_]*)?)$/i.test(c.Query))
      errors.Query='Use SELECT 1 or SELECT COUNT(*) FROM a table.'
    if(c.Kind==='sftp'){
      const original=checks.find(x=>x.ID===c.ID)
      const address=(host.includes(':')?'['+host+']':host)+':'+port
      if(!c.Password && !(original && original.Kind===c.Kind && original.Target===address && original.HostKey===c.HostKey && original.User===c.User))
        errors.Password='Enter the password for this connection.'
      if(!c.HostKey.startsWith('SHA256:')) errors.HostKey='Enter the SHA256: server fingerprint.'
      c.Folders.forEach((f,i)=>{
        if(!f.Path.trim() || c.Folders.slice(0,i).some(x=>x.Path===f.Path))errors['folder'+i+'Path']='Enter a unique folder path.'
        if(f.MaxFiles!=null)range('folder'+i+'MaxFiles',f.MaxFiles,0,Number.MAX_SAFE_INTEGER)
        if(f.MaxAgeMinutes!=null)range('folder'+i+'MaxAgeMinutes',f.MaxAgeMinutes,1,Number.MAX_SAFE_INTEGER)
      })
    }
  }
  range('Heartbeat',c.Heartbeat,5,86400)
  if(c.IdleInterval!==0)range('IdleInterval',c.IdleInterval,5,604800)
  range('Timeout',c.Timeout,1,120)
  range('Retries',c.Retries,0,20)
  return errors
}
