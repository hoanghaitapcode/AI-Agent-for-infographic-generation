import { afterEach, describe, expect, it, vi } from "vitest";
import { cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { AgentChat } from "./AgentChat";
import { HomeContext } from "@/components/layouts/HomeContext";
import { readHistory, writeHistory, type SavedChat } from "./history";
import { agentRequest, chat, AgentStreamError, AgentHttpError, waitHistoryRun, type AgentStatus } from "./client";

vi.mock("next-intl", () => ({ useLocale: () => "en" }));
vi.mock("./client", async (importOriginal) => {
  const original=await importOriginal<typeof import("./client")>();
  return {...original,agentRequest:vi.fn(),chat:vi.fn(),waitHistoryRun:vi.fn()};
});
const state:AgentStatus={
  cli:[
    {agent:"codex",installed:true,authenticated:true,loginCommand:"codex login",info:{models:[{id:"default",label:"Default"}]}},
    {agent:"claude",installed:true,authenticated:true,loginCommand:"claude auth login"},
    {agent:"gemini",installed:true,authenticated:null,loginCommand:"gemini"},
  ],
  openai:{connected:false,planEnabled:false,email:null},
  capabilities:{sandbox:"workspace-write",skills:[{id:"infographic",label:"Infographic skill"}],imageTool:false},
};
function mockCompanion(){
  vi.mocked(agentRequest).mockImplementation(async (path)=>{
    if(path==="/api/history")throw new AgentHttpError("Old backend",404);
    if(path==="/api/status")return state as never;
    if(path.startsWith("/api/workspace?"))return {files:[]} as never;
    if(path==="/api/auth/openai/start")return {url:"https://auth.openai.com/api/accounts/authorize?state=fixture"} as never;
    if(path==="/api/auth/cli")return {manual:true,loginCommand:"gemini"} as never;
    throw new Error("Unexpected request "+path);
  });
}
afterEach(()=>{cleanup();localStorage.clear();vi.clearAllMocks();});
describe("InfoCraft embedded agent chat",()=>{
  it("imports browser history into SQLite and sends subsequent turns with a durable run id",async()=>{
    mockCompanion();const base=vi.mocked(agentRequest).getMockImplementation()!;
    const old:SavedChat={id:"old-chat",agent:"codex",model:"default",reasoning:"default",tier:"default",skill:"infographic",messages:[{role:"user",content:"First question"},{role:"assistant",content:"Old answer",agent:"codex"}],draft:"",attachments:[],workspaceOpen:false,updatedAt:Date.now()};
    writeHistory("sqlite-import",{activeId:old.id,chats:[old]});let imported=false;
    vi.mocked(agentRequest).mockImplementation(async(path,...args)=>{
      if(path==="/api/history")return {activeId:imported?old.id:"",chats:imported?[old]:[]} as never;
      if(path==="/api/history/import"){imported=true;expect(args[0]).toMatchObject({chat:{id:old.id},active:true});return {ok:true} as never;}
      if(path==="/api/history/save")return {ok:true} as never;
      return base(path,...args);
    });
    vi.mocked(chat).mockResolvedValue({answer:"New answer"});
    render(<HomeContext.Provider value={{userId:"sqlite-import",query:"",setQuery:()=>{},guardNavigation:()=>{},reportNavigationState:()=>{}}}><AgentChat/></HomeContext.Provider>);
    await screen.findByText("Old answer");const input=screen.getByRole("textbox",{name:"Message"});fireEvent.change(input,{target:{value:"Follow up"}});
    await waitFor(()=>expect((screen.getByRole("button",{name:"Send"}) as HTMLButtonElement).disabled).toBe(false));fireEvent.click(screen.getByRole("button",{name:"Send"}));await screen.findByText("New answer");
    expect(vi.mocked(chat).mock.calls.at(-1)?.[0]).toMatchObject({chatId:old.id,durable:{expectedCount:2,runId:expect.any(String)}});
    expect(readHistory("sqlite-import")?.chats[0].messages).toHaveLength(2); // unchanged migration backup
  });
  it("reattaches an existing SQLite run instead of sending the user prompt again",async()=>{
    mockCompanion();const base=vi.mocked(agentRequest).getMockImplementation()!;
    const saved:SavedChat={id:"running-chat",agent:"codex",model:"default",reasoning:"default",tier:"default",skill:"infographic",messages:[],draft:"Create an image",attachments:[],workspaceOpen:false,updatedAt:Date.now(),activeRun:{id:"existing-run",chatId:"running-chat",agent:"codex",prompt:"Create an image",status:"running"}};
    vi.mocked(agentRequest).mockImplementation(async(path,...args)=>{if(path==="/api/history")return {activeId:saved.id,chats:[saved]} as never;if(path==="/api/history/save")return {ok:true} as never;return base(path,...args);});
    vi.mocked(waitHistoryRun).mockResolvedValue({answer:"Restored answer"});
    render(<HomeContext.Provider value={{userId:"sqlite-reattach",query:"",setQuery:()=>{},guardNavigation:()=>{},reportNavigationState:()=>{}}}><AgentChat/></HomeContext.Provider>);
    await screen.findByText("Restored answer");expect(waitHistoryRun).toHaveBeenCalledWith("existing-run",expect.any(AbortSignal),expect.any(Function));expect(chat).not.toHaveBeenCalled();
  });
  it("keeps the selected OAuth connection when reopening a CLI conversation and reconnects without resetting the chat",async()=>{
    mockCompanion();
    const base=vi.mocked(agentRequest).getMockImplementation()!;
    const connectionId="a".repeat(64);
    let connected=false;
    vi.mocked(agentRequest).mockImplementation(async(path,...args)=>{
      if(path==="/api/status")return {...state,openai:{connected,planEnabled:connected,email:connected?"fixture@example.com":null,connectionId:connected?connectionId:""}} as never;
      if(path==="/api/openai/models")return {models:[{id:"live-model",label:"Live model"}]} as never;
      if(path==="/api/auth/openai/start"){connected=true;return {url:"https://auth.openai.com/api/accounts/authorize?state=fixture"} as never;}
      if(path==="/api/auth/openai/disconnect"){connected=false;return {} as never;}
      return base(path,...args);
    });
    const popup={location:{href:"about:blank"},opener:window,closed:false,close:vi.fn()};
    const open=vi.spyOn(window,"open").mockReturnValue(popup as unknown as Window);
    vi.mocked(chat).mockResolvedValueOnce({answer:"First answer"}).mockResolvedValueOnce({answer:"OAuth answer"}).mockResolvedValueOnce({answer:"Reconnected answer"});
    render(<HomeContext.Provider value={{userId:"connection-test",query:"",setQuery:()=>{},guardNavigation:()=>{},reportNavigationState:()=>{}}}><AgentChat/></HomeContext.Provider>);
    await screen.findAllByText("Connected");
    const send=async(text:string)=>{fireEvent.change(screen.getByRole("textbox",{name:"Message"}),{target:{value:text}}); await waitFor(()=>expect((screen.getByRole("button",{name:"Send"}) as HTMLButtonElement).disabled).toBe(false));fireEvent.click(screen.getByRole("button",{name:"Send"}));};
    const signIn=async()=>{fireEvent.click(await screen.findByRole("button",{name:"Continue with ChatGPT"}));await waitFor(()=>expect(connected).toBe(true));fireEvent.click(screen.getByRole("button",{name:"Refresh"}));await waitFor(()=>expect(screen.getByRole("button",{name:"Reconnect"})).toBeTruthy());};
    try {
      await send("Conversation A");await screen.findByText("First answer");
      const oldId=vi.mocked(chat).mock.calls[0][0].chatId;
      fireEvent.click(screen.getByRole("button",{name:"New chat"}));
      fireEvent.click(screen.getByRole("button",{name:/^ChatGPT/}));
      await signIn();
      fireEvent.click(screen.getByRole("button",{name:/History/}));
      fireEvent.click(screen.getByRole("button",{name:/Conversation A/}));
      await screen.findByText("First answer");
      expect(screen.getByRole("button",{name:/^ChatGPT/}).getAttribute("aria-pressed")).toBe("true");
      expect(screen.getByText(/Using the selected connection/)).toBeTruthy();
      await send("Continue with OAuth");await screen.findByText("OAuth answer");
      const second=vi.mocked(chat).mock.calls[1][0];
      expect(second).toMatchObject({agent:"openai-oauth",chatId:oldId,connectionId,continueAcrossConnection:true});
      expect(second.messages).toHaveLength(3);
      expect(second.restartThread).toBeUndefined();
      fireEvent.click(screen.getByRole("button",{name:"Disconnect"}));
      await waitFor(()=>expect((screen.getByRole("button",{name:"Continue with ChatGPT"}) as HTMLButtonElement).disabled).toBe(false));
      await signIn();
      await send("Continue after reconnect");await screen.findByText("Reconnected answer");
      expect(vi.mocked(chat).mock.calls[2][0]).toMatchObject({agent:"openai-oauth",chatId:oldId,connectionId,continueAcrossConnection:true});
      expect(vi.mocked(chat).mock.calls[2][0].messages).toHaveLength(5);
      expect(screen.queryByRole("alert")).toBeNull();
    }finally{open.mockRestore();}
  });
  it("selects a native image mode, restores it from chat history, and disables it for OAuth",async()=>{
    mockCompanion();
    vi.mocked(chat).mockResolvedValue({answer:"Generated natively",artifacts:[{path:"artifacts/ai-image-test.png",kind:"image",size:200}]});
    const view=()=> <HomeContext.Provider value={{userId:"image-mode-test",query:"",setQuery:()=>{},guardNavigation:()=>{},reportNavigationState:()=>{}}}><AgentChat/></HomeContext.Provider>;
    const mounted=render(view());
    await screen.findAllByText("Connected");
    const mode=screen.getByRole("combobox",{name:"Output mode"}) as HTMLSelectElement;
    expect(mode.value).toBe("auto");
    fireEvent.change(mode,{target:{value:"imagegen"}});
    fireEvent.change(screen.getByRole("textbox",{name:"Message"}),{target:{value:"Create a native infographic"}});
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    await screen.findByText("Generated natively");
    expect(vi.mocked(chat).mock.calls.at(-1)?.[0].outputMode).toBe("imagegen");
    expect(await screen.findByRole("img",{name:"artifacts/ai-image-test.png"})).toBeTruthy();
    await waitFor(()=>expect(readHistory("image-mode-test")?.chats[0].outputMode).toBe("imagegen"));
    mounted.unmount();
    render(view());
    await screen.findByText("Generated natively");
    expect((screen.getByRole("combobox",{name:"Output mode"}) as HTMLSelectElement).value).toBe("imagegen");
    fireEvent.click(screen.getByRole("button",{name:/^ChatGPT/}));
    expect((screen.getByRole("combobox",{name:"Output mode"}) as HTMLSelectElement).value).toBe("auto");
    expect((screen.getByRole("option",{name:/AI Image Generation/}) as HTMLOptionElement).disabled).toBe(true);
  });
  it("returns the draft after an overload and sends a manual retry in the same chat",async()=>{
    mockCompanion();
    vi.mocked(chat).mockImplementationOnce(async(_req,_signal,progress)=>{
      progress({type:"status",label:"reconnecting",attempt:1,maxAttempts:3,remainingSeconds:25});
      throw new AgentStreamError("Overloaded","provider_overloaded");
    }).mockResolvedValueOnce({answer:"Done"});
    render(<AgentChat/>);
    await screen.findAllByText("Connected");
    const input=screen.getByRole("textbox",{name:"Message"}) as HTMLTextAreaElement;
    fireEvent.change(input,{target:{value:"Choose football poster"}});
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    const alert=await screen.findByRole("alert");
    expect(alert.textContent).toContain("model provider is overloaded");
    expect(input.value).toBe("Choose football poster");
    expect(screen.queryByRole("button",{name:"Stop"})).toBeNull();
    expect(vi.mocked(chat).mock.calls).toHaveLength(1);
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    await screen.findByText("Done");
    const calls=vi.mocked(chat).mock.calls.map(([request])=>request);
    expect(calls[1].chatId).toBe(calls[0].chatId);
    expect(calls[1].messages).toEqual(calls[0].messages);
    expect(calls[1].restartThread).toBeUndefined();
  });
  it("hides old renderer profile files and only offers an explicit new thread after resume failure",async()=>{
    mockCompanion();
    const base=vi.mocked(agentRequest).getMockImplementation()!;
    vi.mocked(agentRequest).mockImplementation(async(path,...args)=>{
      if(path.startsWith("/api/workspace?"))return {files:[
        {path:"artifacts/design.svg",size:200,kind:"image"},
        {path:"preview/profile/Default/LOG",size:0,kind:"file"},
        {path:"preview/attempt.png",size:200,kind:"image"},
      ]} as never;
      return base(path,...args);
    });
    vi.mocked(chat).mockResolvedValueOnce({answer:"Created",artifacts:[{path:"artifacts/design.svg",size:200,kind:"image"}]})
      .mockRejectedValueOnce(new AgentStreamError("No native thread was started.","resume_required"))
      .mockResolvedValueOnce({answer:"Continued"});
    render(<AgentChat/>);
    await screen.findAllByText("Connected");
    const input=screen.getByRole("textbox",{name:"Message"});
    fireEvent.change(input,{target:{value:"Create infographic"}});
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    await screen.findByText("Created");
    await screen.findByText("artifacts/design.svg");
    expect(screen.queryByText("preview/profile/Default/LOG")).toBeNull();
    expect(screen.queryByText("preview/attempt.png")).toBeNull();
    fireEvent.change(input,{target:{value:"Edit it"}});
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    const recovery=await screen.findByRole("button",{name:"Continue in new native thread"});
    expect(vi.mocked(chat).mock.calls).toHaveLength(2);
    fireEvent.click(recovery);
    await screen.findByText("Continued");
    const calls=vi.mocked(chat).mock.calls.map(([request])=>request);
    expect(calls[2].chatId).toBe(calls[0].chatId);
    expect(calls[2].restartThread).toBe(true);
    expect(calls[2].messages).toEqual(calls[1].messages);
  });
  it("renders provider cards in dashboard and submits a Claude chat without navigation",async()=>{
    mockCompanion();
    vi.mocked(chat).mockResolvedValue({answer:"Choose PNG or Canvas Editor."});
    render(<AgentChat/>);
    await screen.findAllByText("Connected");
    expect(screen.getByText("Local template & skill")).toBeTruthy();
    expect(screen.queryByText("InfoCraft MCP")).toBeNull();
    fireEvent.click(screen.getByRole("button",{name:/Claude Code/}));
    fireEvent.change(screen.getByRole("textbox",{name:"Message"}),{target:{value:"Create an infographic"}});
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    await screen.findByText("Choose PNG or Canvas Editor.");
    expect(chat).toHaveBeenCalledWith(expect.objectContaining({agent:"claude",messages:[{role:"user",content:"Create an infographic"}]}),expect.any(AbortSignal),expect.any(Function));
    expect(screen.queryByText("Open local AI Agent")).toBeNull();
    fireEvent.click(screen.getByRole("button",{name:"New chat"}));
    expect(screen.queryByText("Choose PNG or Canvas Editor.")).toBeNull();
  });
  it("dismisses a resume error and retries in the same chat with history and artifact",async()=>{
    mockCompanion();
    const base=vi.mocked(agentRequest).getMockImplementation()!;
    vi.mocked(agentRequest).mockImplementation(async (path,...args)=>{
      if(path.startsWith("/api/workspace?"))return {files:[{path:"artifacts/design.html",size:200,kind:"html"}]} as never;
      return base(path,...args);
    });
    vi.mocked(chat).mockResolvedValueOnce({answer:"Created artifacts/design.html"})
      .mockRejectedValueOnce(new Error("Codex thread/resume failed."))
      .mockResolvedValueOnce({answer:"Updated artifacts/design.html"});
    render(<AgentChat/>);
    await screen.findAllByText("Connected");
    const message=screen.getByRole("textbox",{name:"Message"});
    const send=()=>fireEvent.click(screen.getByRole("button",{name:"Send"}));
    fireEvent.change(message,{target:{value:"Create an artifact"}});send();
    await screen.findByText("Created artifacts/design.html");
    fireEvent.click(screen.getByRole("button",{name:/Files & artifacts/}));
    await screen.findByText("artifacts/design.html");
    fireEvent.change(message,{target:{value:"Edit the same artifact"}});send();
    await screen.findByRole("alert");
    expect((message as HTMLTextAreaElement).value).toBe("Edit the same artifact");
    fireEvent.click(screen.getByRole("button",{name:"Dismiss error"}));
    expect(screen.queryByRole("alert")).toBeNull();
    expect(screen.getByText("Created artifacts/design.html")).toBeTruthy();
    expect(screen.getByText("artifacts/design.html")).toBeTruthy();
    send();
    await screen.findByText("Updated artifacts/design.html");
    const requests=vi.mocked(chat).mock.calls.map(([request])=>request);
    expect(requests.map(r=>r.chatId)).toEqual([requests[0].chatId,requests[0].chatId,requests[0].chatId]);
    expect(requests[2].messages).toEqual([
      {role:"user",content:"Create an artifact"},
      {role:"assistant",content:"Created artifacts/design.html"},
      {role:"user",content:"Edit the same artifact"},
    ]);
  });
  it("renders a compact PNG preview inside the answer and opens the full artifact viewer",async()=>{
    mockCompanion();
    const artifact={path:"artifacts/design.png",size:18200,kind:"image" as const,modifiedAt:123};
    vi.mocked(chat).mockResolvedValue({answer:"[Open design](artifacts/design.png)",artifacts:[artifact]});
    render(<AgentChat/>);
    await screen.findAllByText("Connected");
    const message=screen.getByRole("textbox",{name:"Message"}) as HTMLTextAreaElement;
    expect(message.rows).toBe(1);
    fireEvent.change(message,{target:{value:"Create a PNG"}});
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    const image=await screen.findByRole("img",{name:artifact.path});
    expect(image.getAttribute("src")).toContain("path=artifacts%2Fdesign.png");
    fireEvent.click(image);
    const dialog=await screen.findByRole("dialog");
    expect(dialog.textContent).toContain("design.png");
    expect(screen.getByRole("button",{name:"100%"})).toBeTruthy();
    fireEvent.click(screen.getByRole("button",{name:"100%"}));
    expect(screen.getByRole("button",{name:"Fit to screen"})).toBeTruthy();
    fireEvent.click(screen.getByRole("button",{name:"Close preview"}));
    expect(screen.queryByRole("dialog")).toBeNull();
  });
  it("restores account-scoped history after leaving the AI Agent page and reopens previous conversations",async()=>{
    mockCompanion();vi.mocked(chat).mockResolvedValue({answer:"Your artifact is ready.",artifacts:[{path:"artifacts/history.svg",kind:"image",size:200}]});
    const view=(id:string)=><HomeContext.Provider value={{userId:id,query:"",setQuery:()=>{},guardNavigation:()=>{},reportNavigationState:()=>{}}}><AgentChat/></HomeContext.Provider>;
    const mounted=render(view("history-test"));
    await screen.findAllByText("Connected");
    const input=screen.getByRole("textbox",{name:"Message"});
    fireEvent.change(input,{target:{value:"Create cacao infographic"}});
    await waitFor(()=>expect((screen.getByRole("button",{name:"Send"}) as HTMLButtonElement).disabled).toBe(false));
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    await screen.findByText("Your artifact is ready.");
    await waitFor(()=>expect(readHistory("history-test")?.chats[0].messages.length).toBe(2));
    const chatId=vi.mocked(chat).mock.calls.at(-1)![0].chatId;
    mounted.unmount();
    const reopened=render(view("history-test"));
    await screen.findByText("Your artifact is ready.");
    expect(await screen.findByRole("img",{name:"artifacts/history.svg"})).toBeTruthy();
    fireEvent.click(screen.getByRole("button",{name:"New chat"}));
    expect(screen.queryByText("Your artifact is ready.")).toBeNull();
    fireEvent.click(screen.getByRole("button",{name:/History/}));
    fireEvent.click(screen.getByRole("button",{name:/Create cacao infographic/}));
    await screen.findByText("Your artifact is ready.");
    fireEvent.change(screen.getByRole("textbox",{name:"Message"}),{target:{value:"Make it green"}});
    fireEvent.click(screen.getByRole("button",{name:"Send"}));
    await waitFor(()=>expect(vi.mocked(chat).mock.calls.at(-1)![0].messages).toHaveLength(3));
    expect(vi.mocked(chat).mock.calls.at(-1)![0].chatId).toBe(chatId);
    await waitFor(()=>expect(readHistory("history-test")?.chats.find(c=>c.id===chatId)?.messages.length).toBe(4));
    reopened.unmount();
    render(view("different-user"));
    await screen.findAllByText("Connected");
    expect(screen.queryByText("Your artifact is ready.")).toBeNull();
  });
  it("offers the official Gemini interactive login and retains chat within InfoCraft",async()=>{
    mockCompanion();render(<AgentChat/>);
    await screen.findAllByText("Connected");
    fireEvent.click(screen.getByRole("button",{name:/Gemini CLI/}));
    fireEvent.click(screen.getByRole("button",{name:"Sign in with CLI"}));
    await screen.findByText("Run the command below in a terminal, then refresh.");
    expect(agentRequest).toHaveBeenCalledWith("/api/auth/cli",{agent:"gemini"});
    expect(screen.getByText("Choose Sign in with Google in the CLI.")).toBeTruthy();
  });
  it("opens only the ChatGPT authorization popup and keeps the dashboard chat rendered",async()=>{
    mockCompanion();
    const popup={location:{href:"about:blank"},opener:window,closed:false,close:vi.fn()};
    const open=vi.spyOn(window,"open").mockReturnValue(popup as unknown as Window);
    render(<AgentChat/>);
    await screen.findAllByText("Connected");
    fireEvent.click(screen.getByRole("button",{name:/ChatGPT/}));
    fireEvent.click(screen.getByRole("button",{name:"Continue with ChatGPT"}));
    await waitFor(()=>expect(popup.location.href).toMatch(/^https:\/\/auth.openai.com/));
    expect(open).toHaveBeenCalledWith("about:blank","_blank",expect.stringContaining("popup"));
    expect(agentRequest).toHaveBeenCalledWith("/api/auth/openai/start",{newAccount:false});
    expect(screen.getByRole("textbox",{name:"Message"})).toBeTruthy();
    fireEvent.click(screen.getByRole("button",{name:"Stop waiting"}));
    expect(popup.close).toHaveBeenCalled();
  });
  it("shows a local service setup instruction instead of a separate agent tab when offline",async()=>{
    vi.mocked(agentRequest).mockRejectedValue(new Error("fetch failed"));render(<AgentChat/>);
    await screen.findByText("Go backend is not available");
    expect(screen.getByText("cd backend && go run ./cmd/api")).toBeTruthy();
    await waitFor(()=>expect((screen.getByRole("button",{name:"Send"}) as HTMLButtonElement).disabled).toBe(true));
  });
});
