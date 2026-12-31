import { describe, expect, it, vi } from "vitest";
import { readAgentStream, agentRequest, workspaceFileUrl, chat, waitHistoryRun } from "./client";
function stream(chunks:string[]){
  const encode=new TextEncoder();
  return new ReadableStream<Uint8Array>({ start(c){for(const chunk of chunks)c.enqueue(encode.encode(chunk));c.close();} });
}
describe("embedded agent SSE",()=>{
  it("handles split events and returns the final answer",async()=>{
    const events:unknown[]=[];
    const result=await readAgentStream(stream(['event: progress\ndata: {"type":"delta","text":"hel','lo"}\n\nevent: end\ndata: {"answer":"hello"}\n\n']),e=>events.push(e));
    expect(events).toEqual([{type:"delta",text:"hello"}]);expect(result.answer).toBe("hello");
  });
  it("rejects error and early end instead of reporting a successful response",async()=>{
    await expect(readAgentStream(stream(['event: error\ndata: {"error":"Canceled."}\n\n']),()=>{})).rejects.toThrow("Canceled.");
    await expect(readAgentStream(stream(['event: progress\ndata: {"type":"status","label":"connecting"}\n\n']),()=>{})).rejects.toThrow("before completion");
  });
  it("bounds reconnect even when token updates keep the stream open",async()=>{
    vi.useFakeTimers();
    const cancel=vi.fn();
    const encode=new TextEncoder();
    let controller!:ReadableStreamDefaultController<Uint8Array>;
    const body=new ReadableStream<Uint8Array>({start(c){controller=c;},cancel});
    try {
      const result=readAgentStream(body,()=>{},{idleMs:1000,reconnectMs:50});
      const failure=expect(result).rejects.toMatchObject({code:"reconnect_timeout"});
      controller.enqueue(encode.encode('event: progress\ndata: {"type":"status","label":"reconnecting"}\n\n'));
      await vi.advanceTimersByTimeAsync(25);
      controller.enqueue(encode.encode('event: progress\ndata: {"type":"usage","inputTokens":343181,"outputTokens":3506}\n\n'));
      await vi.advanceTimersByTimeAsync(30);
      await failure;
      expect(cancel).toHaveBeenCalledTimes(1);
    }finally{vi.useRealTimers();}
  });
  it("preserves the provider overload error code from SSE",async()=>{
    await expect(readAgentStream(stream(['event: error\ndata: {"error":"Overloaded","code":"provider_overloaded"}\n\n']),()=>{})).rejects.toMatchObject({code:"provider_overloaded"});
  });
});


describe("same-origin Go agent API",()=>{
  it("starts a durable run with only the latest message and reads its saved result",async()=>{
    const progress={type:"delta",text:"done"};const request=vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({id:"run-1",status:"running"}),{status:202})).mockResolvedValueOnce(new Response(JSON.stringify({run:{status:"completed",result:{answer:"done"}},events:[{seq:4,progress}],more:false})));
    vi.stubGlobal("fetch",request);
    try{
      const events:unknown[]=[];
      const result=await chat({agent:"codex",chatId:"chat-1",messages:[{role:"user",content:"old"},{role:"assistant",content:"old response"},{role:"user",content:"new"}],skill:true,durable:{runId:"run-1",expectedCount:2,settings:{id:"chat-1",agent:"codex"}}},new AbortController().signal,p=>events.push(p));
      expect(result.answer).toBe("done");expect(events).toEqual([progress]);
      const payload=JSON.parse(request.mock.calls[0][1].body);expect(payload.messages).toEqual([{role:"user",content:"new"}]);expect(payload.runId).toBe("run-1");
      expect(request.mock.calls[1][0]).toBe("/api/agents/history/run?runId=run-1&after=0");
    }finally{vi.unstubAllGlobals();}
  });
  it("replays additional persisted event pages by sequence without submitting a new turn",async()=>{
    const request=vi.fn().mockResolvedValueOnce(new Response(JSON.stringify({run:{status:"completed",result:{answer:"AB"}},events:[{seq:10,progress:{type:"delta",text:"A"}}],more:true}))).mockResolvedValueOnce(new Response(JSON.stringify({run:{status:"completed",result:{answer:"AB"}},events:[{seq:11,progress:{type:"delta",text:"B"}}],more:false})));
    vi.stubGlobal("fetch",request);
    try{const events:unknown[]=[];expect((await waitHistoryRun("run-1",new AbortController().signal,p=>events.push(p))).answer).toBe("AB");expect(events).toHaveLength(2);expect(request.mock.calls[1][0]).toContain("after=10");expect(request.mock.calls.every(c=>c[1].method==="GET")).toBe(true);}finally{vi.unstubAllGlobals();}
  });
  it("uses the authenticated API rewrite, not a separate local server",async()=>{
    const request=vi.fn().mockResolvedValue(new Response(JSON.stringify({ok:true}),{status:200}));
    vi.stubGlobal("fetch",request);
    try{
      await agentRequest("/api/status");
      expect(request).toHaveBeenCalledWith("/api/agents/status",expect.objectContaining({method:"GET",credentials:"same-origin",mode:"same-origin"}));
      expect(workspaceFileUrl("chat-1","artifacts/design.png",true)).toBe("/api/agents/workspace/file?chatId=chat-1&path=artifacts%2Fdesign.png&preview=1");
    }finally{vi.unstubAllGlobals()}
  });
});


describe("SVG handoff after the model turn ends",()=>{
  it("does not rasterize any SVG in AI Image Generation mode and accepts stream heartbeats",async()=>{
    const source={path:"artifacts/unexpected.svg",size:100,kind:"image"};
    const request=vi.fn().mockResolvedValueOnce(new Response(': keep-alive\n\nevent: end\ndata: '+JSON.stringify({answer:"Imagegen unavailable",artifacts:[source]})+'\n\n'));
    vi.stubGlobal("fetch",request);
    try {
      await chat({agent:"codex",chatId:"chat-1",messages:[{role:"user",content:"Create an AI image"}],skill:true,outputMode:"imagegen"},new AbortController().signal,()=>{});
      expect(request).toHaveBeenCalledTimes(1);
      expect(JSON.parse(request.mock.calls[0][1].body)).toMatchObject({outputMode:"imagegen"});
    }finally{vi.unstubAllGlobals()}
  });
  it("renders SVG in the current browser and persists PNG without another model call",async()=>{
    const markup='<svg xmlns="http://www.w3.org/2000/svg" width="80" height="100"><rect width="80" height="100"/></svg>';
    const source={path:"artifacts/design.svg",size:new TextEncoder().encode(markup).length,kind:"image",modifiedAt:123};
    const png={path:"artifacts/design.png",size:8,kind:"image",modifiedAt:124,sourcePath:source.path};
    const request=vi.fn()
      .mockResolvedValueOnce(new Response('event: end\ndata: '+JSON.stringify({answer:"Design saved",artifacts:[source]})+'\n\n',{headers:{"Content-Type":"text/event-stream"}}))
      .mockResolvedValueOnce(new Response(markup,{headers:{"Content-Type":"image/svg+xml"}}))
      .mockResolvedValueOnce(new Response(JSON.stringify({file:png}),{headers:{"Content-Type":"application/json"}}));
    const create=vi.fn(()=> "blob:svg-fixture"),revoke=vi.fn();
    const oldCreate=URL.createObjectURL,oldRevoke=URL.revokeObjectURL;
    URL.createObjectURL=create;URL.revokeObjectURL=revoke;
    class FakeImage {
      onload:(()=>void)|null=null;onerror:(()=>void)|null=null;
      set src(_value:string){queueMicrotask(()=>this.onload?.());}
    }
    vi.stubGlobal("Image",FakeImage);vi.stubGlobal("fetch",request);
    const draw=vi.fn();
    const context=vi.spyOn(HTMLCanvasElement.prototype,"getContext").mockImplementation(()=>({drawImage:draw}) as unknown as CanvasRenderingContext2D);
    const toBlob=vi.spyOn(HTMLCanvasElement.prototype,"toBlob").mockImplementation(callback=>callback(new Blob([new Uint8Array([137,80,78,71,13,10,26,10])],{type:"image/png"})));
    try {
      const progress:unknown[]=[];
      const result=await chat({agent:"openai-oauth",chatId:"chat-1",messages:[{role:"user",content:"Design an infographic"}],skill:true},new AbortController().signal,p=>progress.push(p));
      expect(result.artifacts).toEqual([source,png]);
      expect(progress).toContainEqual({type:"status",label:"exporting_png"});
      expect(request).toHaveBeenCalledTimes(3);
      expect(JSON.parse(request.mock.calls[0][1].body)).toMatchObject({browserSVG:true,agent:"openai-oauth"});
      expect(request.mock.calls[2][0]).toBe("/api/agents/workspace/render/browser");
      expect(JSON.parse(request.mock.calls[2][1].body)).toMatchObject({chatId:"chat-1",path:source.path,modifiedAt:123,size:source.size});
      expect(draw).toHaveBeenCalledWith(expect.anything(),0,0,80,100);
      expect(revoke).toHaveBeenCalledWith("blob:svg-fixture");
    }finally{context.mockRestore();toBlob.mockRestore();vi.unstubAllGlobals();URL.createObjectURL=oldCreate;URL.revokeObjectURL=oldRevoke;}
  });
});
