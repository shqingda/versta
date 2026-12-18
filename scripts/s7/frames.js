async function sample(set, get, apply) {
  const out = window.webkit.messageHandlers.sample;
  const frame = () => new Promise(resolve => requestAnimationFrame(resolve));
  const now = () => performance.now();
  const paint = async () => {await frame(); await frame()};
  while(!document.querySelector(".composer textarea") || !document.querySelector(".scroll")) await frame();
  await paint();
  const result = { ready: now(), visibility: document.visibilityState, width: innerWidth };
  result.visibilityChanges=0;
  document.addEventListener("visibilitychange", () => result.visibilityChanges++);
  out.postMessage("ready");
  const scroll = document.querySelector(".scroll");
  const patch = ops => set(apply(get(),{rev:get().rev+1,ops}));
  const ops = [], order=[];
  for(let i=0;i<5000;i++){
    const id="row-"+i;
    const text=i%2?"检查 `parser.go` 的边界。\n\n- 保留 UTF-8\n- 处理空行\n\n```go\nif n < "+i+" { return nil }\n```":"第 "+i/2+" 轮请求";
    order.push(id);
    ops.push({op:"upsert",coll:"items",id,value:{id,kind:i%2?"agent_message":"user_message",text,streaming:i===4999}});
  }
  ops.push({op:"order",coll:"items",value:order});
  const raw=JSON.stringify(ops);
  result.chars=raw.length;
  let at=now();
  const decoded=JSON.parse(raw);
  result.decode=now()-at;
  patch(decoded);
  result.patch=now()-at-result.decode;
  await paint();
  result.loaded=now()-at;
  result.height=scroll.scrollHeight;
  if(result.height<50000)throw Error("history not rendered");
  const input=document.querySelector(".composer textarea");
  result.input=[];
  for(let i=0;i<24;i++){
    window.phase="input "+i;
    at=now();
    Object.getOwnPropertyDescriptor(HTMLTextAreaElement.prototype,"value").set.call(input,"测试输入 "+i);
    input.dispatchEvent(new InputEvent("input",{bubbles:true}));
    await paint();
    result.input.push(now()-at);
  }
  for(const phase of ["idle","scroll","stream"]){
    scroll.scrollTop=scroll.scrollHeight;
    await paint();
    const samples=[];
    let last=await frame();
    for(let i=0;i<(phase==="idle"?30:180);i++){
      window.phase=phase+" "+i;
      if(phase==="scroll")scroll.scrollTop-=24;
      if(phase==="stream")patch([{coll:"items",op:"append",id:"row-4999",value:i%12?" 测试":"\n\n**标题**\n\n"}]);
      const stamp=await frame();
      samples.push(+(stamp-last).toFixed(2));last=stamp;
    }
    result[phase]=samples;
  }
  result.tail=scroll.scrollHeight-scroll.scrollTop-scroll.clientHeight;
  out.postMessage(result);
}
