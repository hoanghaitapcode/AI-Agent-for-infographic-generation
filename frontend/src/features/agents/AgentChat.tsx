"use client";

import { useCallback, useContext, useEffect, useRef, useState, type FormEvent, type KeyboardEvent } from "react";
import { useLocale } from "next-intl";
import { ArrowUp, Bot, Check, CircleAlert, Clipboard, Code2, FileDown, FileImage, History, LoaderCircle, Paperclip, Plus, RefreshCw, Sparkles, Square, Terminal, X } from "lucide-react";
import { Button } from "@/components/ui/button";
import {
  agentRequest, chat, codexMode, downloadWorkspaceFile, fileBase64, workspacePath, visibleWorkspaceFile, AgentStreamError, AgentHttpError, waitHistoryRun,
  type AgentId, type AgentStatus, type DurableRun, type ChatRequest, type Option, type OutputMode, type Progress, type WorkspaceFile,
} from "./client";
import styles from "./AgentChat.module.css";
import { HomeContext } from "@/components/layouts/HomeContext";
import { ArtifactImage, ArtifactIcon, ArtifactViewer, ChatText, InlineArtifacts } from "./ArtifactPreview";
import { chatTitle, hasContent, readHistory, writeHistory, loadServerHistory, historySettings, saveServerHistory, type DisplayMessage, type SavedChat } from "./history";

const providers = [
  { id: "codex", label: "Codex CLI", icon: Code2, color: "codex" },
  { id: "gemini", label: "Gemini CLI", icon: Sparkles, color: "gemini" },
  { id: "claude", label: "Claude Code", icon: Terminal, color: "claude" },
  { id: "openai-oauth", label: "ChatGPT", icon: Bot, color: "chatgpt" },
] as const;
const defaultOption: Option = { id: "default", label: "Default" };
const errorText = (e: unknown) => e instanceof Error ? e.message : "Agent request failed.";
const createChatId = () => crypto.randomUUID();
type PendingTurn = { prompt: string; text: string; status: string; tools: Record<string, Extract<Progress, {type:"tool"}>>; plan: {step:string;status:string}[]; usage?: string };

export function AgentChat() {
  const vi = useLocale() === "vi";
  const userId=useContext(HomeContext)?.userId;
  const tr = (v: string, e: string) => vi ? v : e;
  const [agent, setAgent] = useState<AgentId>("codex");
  const [status, setStatus] = useState<AgentStatus | null>(null);
  const [checking, setChecking] = useState(true);
  const [offline, setOffline] = useState(false);
  const [loginNote, setLoginNote] = useState("");
  const [oauthModels, setOauthModels] = useState<Option[]>([]);
  const [model, setModel] = useState("default");
  const [reasoning, setReasoning] = useState("default");
  const [tier, setTier] = useState("default");
  const [skill, setSkill] = useState("infographic");
  const [outputMode, setOutputMode] = useState<OutputMode>("auto");
  const [oauthConnectionId, setOAuthConnectionId] = useState<string>();
  const [chatId, setChatId] = useState(createChatId);
  const [messages, setMessages] = useState<DisplayMessage[]>([]);
  const [prompt, setPrompt] = useState("");
  const [pending, setPending] = useState<PendingTurn | null>(null);
  const [lastPartial,setLastPartial]=useState("");
  const partialRef=useRef("");
  const [busy, setBusy] = useState(false);
  const [authBusy, setAuthBusy] = useState(false);
  const [error, setError] = useState("");
  const [resumeProblem,setResumeProblem]=useState(false);
  const [files, setFiles] = useState<WorkspaceFile[]>([]);
  const [attachments, setAttachments] = useState<string[]>([]);
  const [workspaceOpen, setWorkspaceOpen] = useState(false);
  const [copied, setCopied] = useState(false);
  const [preview,setPreview]=useState<WorkspaceFile|null>(null);
  const [archives,setArchives]=useState<SavedChat[]>([]);
  const [historyOpen,setHistoryOpen]=useState(false);
  const [historyReady,setHistoryReady]=useState(!userId);
  const [historyOwner,setHistoryOwner]=useState<string|undefined>();
  const [remoteHistory,setRemoteHistory]=useState(false);
  const [historyUnavailable,setHistoryUnavailable]=useState(false);
  const [reattach,setReattach]=useState<{saved:SavedChat;run:DurableRun}|null>(null);
  const ownerRef=useRef(userId);ownerRef.current=userId;
  const [storageWarning,setStorageWarning]=useState(false);
  const lastSavedAt=useRef(0);
  const currentChatId=useRef(chatId);
  const active = useRef<AbortController | null>(null);
  const authPoll = useRef<ReturnType<typeof setInterval> | null>(null);
  const statusAbort = useRef<AbortController | null>(null);
  const workspaceAbort = useRef<AbortController | null>(null);
  const transcriptRef = useRef<HTMLDivElement>(null);
  const followTail = useRef(true);
  const fileRef = useRef<HTMLInputElement>(null);
  const inputRef = useRef<HTMLTextAreaElement>(null);
  const popup = useRef<Window | null>(null);
  const connectionChosen = useRef(false);

  const refresh = useCallback(async () => {
    statusAbort.current?.abort();
    const controller = new AbortController(); statusAbort.current = controller;
    setChecking(true);
    try {
      const result = await agentRequest<AgentStatus>("/api/status", undefined, controller.signal);
      if (controller.signal.aborted) return;
      setStatus(result); setOffline(false);
      if (result.openai.planEnabled) {
        try {
          const { models } = await agentRequest<{ models: Option[] }>("/api/openai/models", undefined, controller.signal);
          if (!controller.signal.aborted) setOauthModels(models);
        } catch { if (!controller.signal.aborted) setOauthModels([]); }
      } else setOauthModels([]);
      return result;
    } catch (e) {
      if (!controller.signal.aborted) { setOffline(true); setStatus(null); setOauthModels([]); }
      if (!(e instanceof DOMException && e.name === "AbortError")) return undefined;
    } finally { if (!controller.signal.aborted) setChecking(false); }
  }, []);
  const refreshFiles = useCallback(async (id: string) => {
    workspaceAbort.current?.abort();
    const controller = new AbortController(); workspaceAbort.current = controller;
    try {
      const data = await agentRequest<{ files: WorkspaceFile[] }>(workspacePath(id), undefined, controller.signal);
      if (!controller.signal.aborted) setFiles(data.files.filter(f=>visibleWorkspaceFile(f.path)));
    } catch { /* The connection panel reports backend availability. */ }
  }, []);
  const applySavedChat=useCallback((saved:SavedChat, selectedConnection?:AgentId)=>{
    followTail.current=true;
    const target=saved.activeRun?saved.activeRun.agent:selectedConnection??saved.agent;
    const sameAgent=target===saved.agent;
    setOAuthConnectionId(saved.oauthConnectionId);
    setOutputMode(saved.outputMode==="imagegen"&&target!=="codex"?"auto":saved.outputMode??"auto");
    workspaceAbort.current?.abort();currentChatId.current=saved.id;setChatId(saved.id);setAgent(target);setModel(sameAgent?saved.model:"default");setReasoning(sameAgent?saved.reasoning:"default");setTier(sameAgent?saved.tier:"default");setSkill(saved.skill);
    setMessages(saved.messages);setPrompt(saved.draft);setAttachments(saved.attachments);setWorkspaceOpen(saved.workspaceOpen);
    setFiles([]);setPending(null);setError(saved.lastRun?.error??"");setResumeProblem(saved.lastRun?.code==="resume_required");setLoginNote("");setPreview(null);
    setLastPartial(saved.lastRun?.partial??"");partialRef.current="";
    setReattach(saved.activeRun?{saved,run:saved.activeRun}:null);
    setBusy(!!saved.activeRun);
  },[]);
  useEffect(()=>{
    if(!userId)return;
    const controller=new AbortController();
    const timer=setTimeout(()=>{
      setHistoryReady(false);setRemoteHistory(false);setHistoryUnavailable(false);setHistoryOwner(undefined);
      active.current?.abort();setReattach(null);
      void (async()=>{
        let saved;let durable=false;let unavailable=false;
        try{saved=await loadServerHistory(userId,controller.signal);durable=true;}
        catch(e){if(controller.signal.aborted)return;saved=readHistory(userId);unavailable=!(e instanceof AgentHttpError&&e.status===404);}
        if(controller.signal.aborted)return;
        const current=saved?.chats.find(c=>c.id===saved.activeId)??saved?.chats[0];
        if(current)applySavedChat(current);
        else {const id=createChatId();currentChatId.current=id;setChatId(id);setMessages([]);setPrompt("");setAttachments([]);setPending(null);setBusy(false);setError("");setLastPartial("");setResumeProblem(false);setFiles([]);setPreview(null);setOAuthConnectionId(undefined);}
        setArchives((saved?.chats??[]).filter(c=>c.id!==current?.id&&hasContent(c)));
        setRemoteHistory(durable);setHistoryUnavailable(unavailable);setStorageWarning(unavailable);setHistoryOwner(userId);setHistoryReady(true);
      })();
    },0);
    return()=>{clearTimeout(timer);controller.abort();};
  },[userId,applySavedChat]);
  useEffect(()=>{
    if(!historyReady||!userId||historyOwner!==userId||historyUnavailable)return;
    lastSavedAt.current=Date.now();
    const current:SavedChat={id:chatId,agent,model,reasoning,tier,skill,outputMode,oauthConnectionId,messages,draft:pending?.prompt??prompt,attachments,workspaceOpen,updatedAt:lastSavedAt.current};
    if(!remoteHistory){
      const saved=writeHistory(userId,{activeId:chatId,chats:[current,...archives.filter(c=>c.id!==chatId)]});
      const timer=setTimeout(()=>setStorageWarning(!saved),0);
      return()=>clearTimeout(timer);
    }
    if(busy)return; // The active run owns its transcript and pending draft.
    const controller=new AbortController();
    const timer=setTimeout(()=>{
      void saveServerHistory(current,controller.signal).then(()=>{if(!controller.signal.aborted)setStorageWarning(false);},()=>{if(!controller.signal.aborted)setStorageWarning(true);});
    },150);
    return()=>{clearTimeout(timer);controller.abort();};
  },[historyReady,historyOwner,remoteHistory,historyUnavailable,busy,userId,chatId,agent,model,reasoning,tier,skill,outputMode,oauthConnectionId,messages,prompt,pending?.prompt,attachments,workspaceOpen,archives]);
  useEffect(()=>{
    if(!reattach||!remoteHistory||historyOwner!==userId)return;
    const {saved,run}=reattach;const controller=new AbortController();active.current=controller;
    partialRef.current="";setLastPartial("");setBusy(true);setPrompt("");setPending({prompt:saved.draft||run.prompt,text:"",status:"Reconnecting…",tools:{},plan:[]});
    void waitHistoryRun(run.id,controller.signal,p=>{
      if(controller.signal.aborted)return;
      if(p.type==="delta")partialRef.current+=p.text;
      setPending(prev=>{if(!prev)return prev;switch(p.type){
        case "delta":return {...prev,text:prev.text+p.text,status:"Responding…"};
        case "status":return {...prev,status:p.label};
        case "tool":return {...prev,tools:{...prev.tools,[p.id]:p}};
        case "plan":return {...prev,plan:p.steps};
        case "usage":return {...prev,usage:`${p.inputTokens??"-"} in / ${p.outputTokens??"-"} out`};
      }});
    }).then(result=>{
      if(controller.signal.aborted)return;
      setMessages([...saved.messages,{role:"user",content:run.prompt},{role:"assistant",content:result.answer,agent:run.agent,artifacts:result.artifacts,warnings:result.warnings}]);
      setAttachments([]);setPrompt("");if(result.artifacts?.length)setWorkspaceOpen(true);
    }).catch(e=>{if(!controller.signal.aborted){setLastPartial(partialRef.current);setPrompt(saved.draft||run.prompt);setError(errorText(e));setResumeProblem(e instanceof AgentStreamError&&e.code==="resume_required");}}).finally(()=>{
      if(!controller.signal.aborted){active.current=null;setPending(null);setBusy(false);setReattach(null);void refreshFiles(saved.id);}
    });
    return()=>controller.abort();
  },[reattach,remoteHistory,historyOwner,userId,refreshFiles]);
  useEffect(() => {
    const initial = setTimeout(() => { void refresh(); }, 0);
    return () => {
      clearTimeout(initial); statusAbort.current?.abort(); workspaceAbort.current?.abort(); active.current?.abort();
      if (authPoll.current) clearInterval(authPoll.current);
    };
  }, [refresh]);
  useEffect(() => {
    if (!status || !codexMode(agent)) return;
    const request=setTimeout(()=>void refreshFiles(chatId),0);
    return ()=>{clearTimeout(request);workspaceAbort.current?.abort();};
  }, [status, agent, chatId, refreshFiles]);
  const scrollToTail = useCallback(() => {
    const transcript = transcriptRef.current;
    if (transcript && followTail.current) transcript.scrollTop = transcript.scrollHeight;
  }, []);
  useEffect(scrollToTail, [messages, pending, workspaceOpen, files.length, attachments.length, scrollToTail]);

  const selected = providers.find(provider => provider.id === agent)!;
  const oauth = agent === "openai-oauth";
  const cli = status?.cli.find(c => c.agent === (oauth ? "codex" : agent));
  const modelOptions = oauth ? oauthModels : cli?.info?.models?.length ? cli.info.models : [defaultOption];
  const chosenModel = modelOptions.find(m => m.id === model)?.id ?? modelOptions[0]?.id ?? "";
  const modelDetail = modelOptions.find(m => m.id === chosenModel);
  const efforts = modelDetail?.reasoningOptions ?? cli?.info?.reasoningOptions ?? [];
  const tiers = modelDetail?.serviceTierOptions ?? [];
  const ready = !!status && !!cli?.installed && (oauth ? status.openai.planEnabled && !!chosenModel : cli.authenticated !== false);
  const locked = busy || authBusy || !historyReady || (!!userId&&historyOwner!==userId);
  const nativeImageAvailable = agent==="codex" && status?.capabilities.sandbox!=="read-only" && cli?.info?.transport!=="exec-json";
  const canSend = ready && !locked && !checking && !historyUnavailable && !!prompt.trim() && (outputMode!=="imagegen" || nativeImageAvailable);
  const previousAgent=messages.slice().reverse().find(m=>m.role==="assistant")?.agent;
  const connectionTransition=messages.length>0&&codexMode(agent)&&((!!previousAgent&&previousAgent!==agent)||(oauth&&!!status?.openai.connectionId&&oauthConnectionId!==status.openai.connectionId));
  function providerState(id: AgentId) {
    if (!status) return checking ? tr("Đang kiểm tra", "Checking") : tr("Chưa kết nối", "Not connected");
    const c = status.cli.find(item => item.agent === (id === "openai-oauth" ? "codex" : id));
    if (id === "openai-oauth") return status.openai.planEnabled && c?.installed ? tr("Đã kết nối", "Connected")
      : status.openai.connected ? tr("Chưa sẵn sàng", "Not ready") : tr("Chưa đăng nhập", "Sign in");
    return !c?.installed ? tr("Chưa cài đặt", "Not installed") : c.loginPending ? tr("Đang đăng nhập", "Signing in")
      : c.authenticated === true ? tr("Đã kết nối", "Connected") : c.authenticated === false ? tr("Chưa đăng nhập", "Sign in") : tr("Chưa xác minh", "Not verified");
  }
  function selectProvider(id: AgentId) {
    if (locked) return;
    connectionChosen.current=true;
    if(id!=="codex"&&outputMode==="imagegen")setOutputMode("auto");
    setAgent(id); setModel("default"); setReasoning("default"); setTier("default"); setLoginNote(""); setError("");
  }
  function stopPolling() {
    if (authPoll.current) clearInterval(authPoll.current);
    authPoll.current = null;
  }
  function beginPolling(id: AgentId) {
    stopPolling();
    let attempts = 0; let polling = false;
    authPoll.current = setInterval(async () => {
      if(polling)return;
      polling=true;
      try {
        const next = await refresh();
        const c = next?.cli.find(item => item.agent === id);
        if (++attempts >= 36 || (id === "openai-oauth" ? (popup.current?.closed && next?.openai.connected) || !!next?.openai.lastAuthError : c?.authenticated === true)) {
          stopPolling(); setAuthBusy(false);
        }
      } finally { polling=false; }
    }, 5000);
  }
  async function connect(newAccount = false) {
    if (locked || !status) return;
    connectionChosen.current=true;
    setError(""); setLoginNote("");
    if (oauth) {
      const windowRef = window.open("about:blank", "_blank", "popup,width=520,height=720");
      if (!windowRef) { setError(tr("Hãy cho phép cửa sổ đăng nhập rồi thử lại.", "Allow the sign-in popup and retry.")); return; }
      popup.current = windowRef; setAuthBusy(true);
      try {
        const result = await agentRequest<{ url: string }>("/api/auth/openai/start", { newAccount });
        const url = new URL(result.url);
        if (url.origin !== "https://auth.openai.com") throw new Error("Invalid OAuth URL.");
        windowRef.opener = null; windowRef.location.href = url.href;
        setLoginNote(tr("Hoàn tất xác thực trong cửa sổ ChatGPT. InfoCraft sẽ tự kiểm tra kết nối.", "Complete sign-in in the ChatGPT window. InfoCraft will check the connection."));
        beginPolling(agent);
      } catch(e) { windowRef.close(); setError(errorText(e)); setAuthBusy(false); }
      return;
    }
    setAuthBusy(true);
    try {
      const result = await agentRequest<{ manual?: boolean; loginCommand?: string }>("/api/auth/cli", { agent });
      if (result.manual) {
        setLoginNote(tr("Mở terminal, chạy lệnh bên dưới rồi bấm Kiểm tra lại.", "Run the command below in a terminal, then refresh."));
        setAuthBusy(false);
      } else {
        setLoginNote(tr("CLI đã được yêu cầu mở trình duyệt. Nếu không mở, hãy dùng lệnh bên dưới.", "The CLI was asked to open your browser. If it does not open, use the command below."));
        beginPolling(agent);
      }
    } catch(e) { setError(errorText(e)); setAuthBusy(false); }
  }
  async function refreshConnection() {
    const next = await refresh();
    if (next) { stopPolling(); setAuthBusy(false); }
  }
  async function disconnect() {
    setError("");setBusy(true);
    try { await agentRequest("/api/auth/openai/disconnect", {}); await refresh(); setLoginNote(""); }
    catch(e) { setError(errorText(e)); }
    finally {setBusy(false);}
  }
  async function testConnection() {
    setBusy(true); setError("");
    try {
      const result=await agentRequest<{ok:boolean;latencyMs:number;detail?:string}>("/api/codex/test",{agent,model:chosenModel,reasoning,serviceTier:tier});
      setLoginNote(result.ok ? tr("Kết nối thành công", "Connection succeeded")+" · "+result.latencyMs+" ms" : result.detail || tr("Kiểm tra thất bại", "Connection test failed"));
    } catch(e) {setError(errorText(e));} finally {setBusy(false);}
  }
  async function upload(selectedFiles: FileList | null) {
    if (!selectedFiles || locked) return;
    const input = Array.from(selectedFiles); if(fileRef.current)fileRef.current.value="";
    if (input.length+attachments.length>10 || input.some(f=>f.size>10*1024*1024)) {
      setError(tr("Tối đa 10 tệp, mỗi tệp không quá 10 MB.", "Up to 10 files, 10 MB per file.")); return;
    }
    setBusy(true); setError(""); setWorkspaceOpen(true);
    try {
      for(const file of input){
        const result=await agentRequest<{file:WorkspaceFile}>("/api/workspace/upload",{chatId,name:file.name,base64:await fileBase64(file)});
        setAttachments(prev=>[...prev,result.file.path]);
      }
      await refreshFiles(chatId);
    } catch(e){setError(errorText(e));} finally {setBusy(false);}
  }
  function currentChat():SavedChat{
    return {id:chatId,agent,model,reasoning,tier,skill,outputMode,oauthConnectionId,messages,draft:prompt,attachments,workspaceOpen,updatedAt:lastSavedAt.current};
  }
  function archiveCurrent(exclude?:string){
    const current=currentChat();
    setArchives(prev=>[...(hasContent(current)?[current]:[]),...prev.filter(c=>c.id!==chatId&&c.id!==exclude)]);
  }
  async function newChat() {
    if(locked)return;
    if(remoteHistory&&userId){
      setBusy(true);
      try{await saveServerHistory({...currentChat(),updatedAt:Date.now()});}
      catch(e){setError(errorText(e));setBusy(false);return;}
      if(ownerRef.current!==userId)return;
      setBusy(false);
    }
    followTail.current=true;
    archiveCurrent();
    const nextId=createChatId();currentChatId.current=nextId;
    setLastPartial("");partialRef.current="";
    workspaceAbort.current?.abort(); setChatId(nextId); setMessages([]); setPending(null);setPrompt("");setError("");setResumeProblem(false);setFiles([]);setAttachments([]);setPreview(null);setOAuthConnectionId(undefined);
  }
  async function openChat(saved:SavedChat){
    if(locked||saved.id===chatId)return;
    if(remoteHistory&&userId){
      setBusy(true);
      try{
        await saveServerHistory({...currentChat(),updatedAt:Date.now()});
        const fresh=await loadServerHistory(userId,new AbortController().signal);
        if(ownerRef.current!==userId)return;
        const next=fresh.chats.find(c=>c.id===saved.id);if(!next)throw new Error("Conversation not found.");
        await saveServerHistory({...next,updatedAt:Date.now()});
        if(ownerRef.current!==userId)return;
        setArchives(fresh.chats.filter(c=>c.id!==next.id&&hasContent(c)));applySavedChat(next,connectionChosen.current&&ready?agent:undefined);setHistoryOpen(false);
      }catch(e){if(ownerRef.current===userId){setError(errorText(e));setBusy(false);}}
      return;
    }
    archiveCurrent(saved.id);applySavedChat(saved,connectionChosen.current&&ready?agent:undefined);setHistoryOpen(false);
  }
  function renderedArtifact(file:WorkspaceFile){
    if(currentChatId.current!==chatId)return;
    setFiles(previous=>previous.some(f=>f.path===file.path)?previous.map(f=>f.path===file.path?file:f):[...previous,file]);
    setMessages(previous=>previous.map(m=>m.artifacts?.some(f=>f.path===file.sourcePath)&&!m.artifacts.some(f=>f.path===file.path)?{...m,artifacts:[...m.artifacts,file]}:m));
  }
  async function send(e: FormEvent|undefined,restartThread=false) {
    e?.preventDefault(); if (!canSend) return;
    followTail.current=true;
    const text = prompt.trim();
    const content = text + (codexMode(agent)&&attachments.length ? "\n\nAttached workspace files: "+attachments.join(", ") : "");
    const sent: DisplayMessage[] = [...messages,{role:"user",content}];
    const data: ChatRequest = { agent,chatId,...(remoteHistory?{durable:{runId:createChatId(),expectedCount:messages.length,settings:historySettings({...currentChat(),draft:text,updatedAt:Date.now()})}}:{}),messages:sent.map(({role,content})=>({role,content})),skill:skill!=="none",...(restartThread?{restartThread:true}:{}),
      ...(codexMode(agent)?{skillId:skill,outputMode,continueAcrossConnection:true,model:chosenModel,reasoning:oauth?"default":reasoning,serviceTier:oauth?"default":tier,attachments,...(oauth&&status?.openai.connectionId?{connectionId:status.openai.connectionId}:{})}: {}) };
    const controller=new AbortController();active.current=controller;setBusy(true);setError("");setResumeProblem(false);setPrompt("");
    setLastPartial("");partialRef.current="";
    setPending({prompt:text,text:"",status:tr("Đang kết nối…","Connecting…"),tools:{},plan:[]});
    const statusText=(progress:Extract<Progress,{type:"status"}>)=>{
      if(progress.label==="connection_thread_started")return tr("Đang tiếp tục bằng kết nối đã chọn…","Continuing with the selected connection…");
      if(progress.label==="reconnecting"){
        const attempt=progress.attempt&&progress.maxAttempts?` (${progress.attempt}/${progress.maxAttempts})`:"";
        const limit=progress.remainingSeconds?tr(` · còn tối đa ${progress.remainingSeconds} giây`,` · up to ${progress.remainingSeconds}s`):"";
        return tr("Đang kết nối lại với model","Reconnecting to model")+attempt+limit;
      }
      const labels:Record<string,string>={connecting:tr("Đang kết nối…","Connecting…"),starting:tr("Đang khởi động agent…","Starting agent…"),running:tr("Đang xử lý…","Working…"),thinking:tr("Đang suy luận…","Thinking…"),resumed:tr("Đã mở lại cuộc trò chuyện","Conversation resumed"),thread_started:tr("Đã kết nối agent","Agent connected"),exporting_png:tr("Đang xuất thiết kế PNG…","Exporting PNG design…"),artifact_handoff:tr("Đã tạo thiết kế, chuyển sang xuất PNG…","Design ready; exporting PNG…"),recovering_thread:tr("Đang tìm lại thread gốc…","Recovering original thread…"),retrying_resume:tr("Đang kết nối lại cuộc trò chuyện…","Reconnecting conversation…")};
      return labels[progress.label]??progress.label;
    };
    try {
      const result=await chat(data,controller.signal,progress=>{
        if(controller.signal.aborted||currentChatId.current!==chatId)return;
        if(progress.type==="delta")partialRef.current+=progress.text;
        setPending(previous=>{
          if(!previous)return previous;
          switch(progress.type) {
            case "delta": return {...previous,text:previous.text+progress.text,status:tr("Đang trả lời…","Responding…")};
            case "status": return {...previous,status:statusText(progress)};
            case "tool": return {...previous,tools:{...previous.tools,[progress.id]:progress}};
            case "plan": return {...previous,plan:progress.steps};
            case "usage": {
              const scope=progress.scope==="sessionCumulative"?tr("Cả phiên: ","Session total: "):"";
              const cached=progress.cachedInputTokens!=null?` (${progress.cachedInputTokens.toLocaleString()} cached)`:"";
              return {...previous,usage:scope+(progress.inputTokens?.toLocaleString()??"-")+" in / "+(progress.outputTokens?.toLocaleString()??"-")+" out"+cached};
            }
          }
        });
      });
      if(controller.signal.aborted||currentChatId.current!==chatId)return;
      setMessages([...sent,{role:"assistant",content:result.answer,agent,...(result.artifacts?.length?{artifacts:result.artifacts}:{}),...(result.warnings?.length?{warnings:result.warnings}:{})}]);setAttachments([]);
      if(oauth&&data.connectionId&&/^[a-f0-9]{64}$/.test(data.connectionId))setOAuthConnectionId(data.connectionId);
      if(result.artifacts?.length)setWorkspaceOpen(true);
    } catch(e) {
      if(currentChatId.current!==chatId)return;
      setLastPartial(partialRef.current);
      setResumeProblem(e instanceof AgentStreamError&&e.code==="resume_required");
      const failureCode=e instanceof AgentStreamError?e.code:undefined;
      const guidance:Record<string,string>={
        provider_overloaded:tr("Dịch vụ model đang quá tải. InfoCraft đã dừng lượt chạy thay vì chờ retry lâu. Hãy đợi vài phút hoặc chọn model khác rồi gửi lại trong cùng cuộc trò chuyện. Tệp và lịch sử vẫn được giữ.","The model provider is overloaded. InfoCraft stopped the turn rather than waiting for a long retry. Wait a few minutes or select another model, then send again in this chat. Files and history are kept."),
        reconnect_timeout:tr("Không kết nối lại được với model trong thời gian cho phép. Đã dừng lượt chạy; hãy gửi lại khi dịch vụ ổn định.","The model connection did not recover in time. The turn was stopped; retry when the provider recovers."),
        reconnect_exhausted:tr("Kết nối model thất bại nhiều lần. Đã dừng lượt chạy và giữ nguyên cuộc trò chuyện.","The model connection repeatedly failed. The turn was stopped and the conversation was kept."),
        stream_timeout:tr("Agent không còn phản hồi. Đã dừng yêu cầu; hãy gửi lại trong cuộc trò chuyện này.","The agent stopped responding. The request was stopped; retry in this chat."),
        imagegen_unavailable:tr("Imagegen cần Codex CLI (app-server) và workspace có quyền ghi. Kiểm tra phiên bản CLI hoặc chọn Auto/SVG/HTML.","Imagegen requires Codex CLI app-server and a writable workspace. Check CLI configuration or select Auto/SVG/HTML."),
        connection_changed:tr("Tài khoản ChatGPT đã thay đổi. Kiểm tra lại kết nối rồi gửi lại; lịch sử và tệp vẫn được giữ.","The ChatGPT account changed. Refresh the connection before sending again; history and files are kept.")
      };
      setPrompt(text);setError(controller.signal.aborted||errorText(e)==="Canceled."?tr("Đã hủy lượt chạy.","Turn cancelled."):(failureCode&&guidance[failureCode])||errorText(e));
    } finally {
      if(currentChatId.current!==chatId)return;
      setPending(null);setBusy(false);active.current=null;
      if(codexMode(agent))void refreshFiles(chatId);
      inputRef.current?.focus();
    }
  }
  async function stop() {
    const controller=active.current;
    if (!controller) return;
    if(remoteHistory){
      try{await agentRequest("/api/chat/cancel",{chatId},AbortSignal.timeout(3000));}
      catch(e){setError(errorText(e));}
      return; // Keep polling until the durable run records its terminal state.
    }
    if(codexMode(agent)) {
      try { await agentRequest("/api/chat/cancel",{chatId},AbortSignal.timeout(3000)); }
      catch { /* The stream abort below also cancels the server request. */ }
      finally { controller.abort(); }
    } else controller.abort();
  }
  function keyDown(e: KeyboardEvent<HTMLTextAreaElement>) {
    if(e.key==="Enter"&&!e.shiftKey&&!e.nativeEvent.isComposing){e.preventDefault();if(canSend)e.currentTarget.form?.requestSubmit();}
  }

  const fileMap=new Map(messages.flatMap(m=>m.artifacts??[]).filter(f=>visibleWorkspaceFile(f.path)).map(f=>[f.path,f]));
  for(const file of files)fileMap.set(file.path,{...fileMap.get(file.path),...file});
  const allFiles=Array.from(fileMap.values());
  const currentTitle=messages.find(m=>m.role==="user")?.content.split("\n")[0].slice(0,90)||prompt.trim().split("\n")[0].slice(0,90);
  return <main className={styles.root}>
    <div className={styles.heading}><div><h1>AI Agent</h1><p>{tr("Tạo infographic cùng các agent chạy trên máy của bạn.","Create infographics with agents running on your computer.")}</p></div>
      <div className={styles.headingActions}>
        <Button type="button" variant="outline" size="sm" aria-expanded={historyOpen} onClick={()=>setHistoryOpen(v=>!v)}><History/>{tr("Lịch sử","History")}{archives.length>0?<span>{archives.length}</span>:null}</Button>
        <Button type="button" variant="outline" size="sm" onClick={newChat} disabled={locked}><Plus />{tr("Chat mới","New chat")}</Button>
      </div></div>
    {historyOpen&&<section className={styles.historyPanel} aria-label={tr("Lịch sử trò chuyện","Chat history")}>
      <div className={styles.historyHeader}><strong>{tr("Lịch sử trò chuyện","Chat history")}</strong><small>{remoteHistory?tr("Lưu trên máy (SQLite)","Saved locally (SQLite)"):tr("Lưu trên trình duyệt này","Saved in this browser")}</small></div>
      {currentTitle&&<div className={styles.historyCurrent}><span>{currentTitle}</span><small>{tr("Đang mở","Current chat")}</small></div>}
      {archives.length?archives.map(saved=><button type="button" key={saved.id} onClick={()=>openChat(saved)} disabled={locked} className={styles.historyEntry}>
        <span>{chatTitle(saved)||tr("Cuộc trò chuyện","Conversation")}</span><small>{providers.find(p=>p.id===saved.agent)?.label} · {new Date(saved.updatedAt).toLocaleString(vi?"vi-VN":"en-US",{dateStyle:"short",timeStyle:"short"})}</small>
      </button>):!currentTitle?<p className={styles.hint}>{tr("Chưa có cuộc trò chuyện đã lưu.","No saved conversations yet.")}</p>:null}
    </section>}
    {storageWarning&&<p className={styles.errorText} role="alert">{tr("Không thể lưu lịch sử mới vào SQLite. Hãy kiểm tra backend và dung lượng lưu trữ.","Unable to save history to SQLite. Check backend and storage space.")}</p>}
    <section className={styles.providerGrid} aria-label={tr("Chọn agent","Choose an agent")}>
      {providers.map(p=><button key={p.id} type="button" className={styles.provider} aria-pressed={agent===p.id} onClick={()=>selectProvider(p.id)} disabled={locked}>
        <span className={styles.providerIcon} data-provider={p.color}><p.icon size={21}/></span><span className={styles.providerText}><strong>{p.label}</strong><small>{providerState(p.id)}</small></span>{agent===p.id&&<Check className={styles.selectedCheck} size={16}/>}
      </button>)}
    </section>
    <section className={styles.connection} aria-label={tr("Kết nối agent","Agent connection")}>
      <div className={styles.connectionTop}><div className={styles.connectionTitle}><span className={ready?styles.onlineDot:styles.offlineDot}/><strong>{selected.label}</strong><span className={styles.connectionState}>{providerState(agent)}</span>
        {(cli?.info?.version||cli?.version)&&<small className={styles.version}>{cli.info?.version||cli.version}</small>}</div>
        <div className={styles.actions}>
          {authBusy&&<Button variant="ghost" size="sm" onClick={()=>{stopPolling();popup.current?.close();setAuthBusy(false);}}>{tr("Dừng chờ","Stop waiting")}</Button>}
          {oauth&&status?.openai.connected&&<Button variant="ghost" size="sm" onClick={()=>void disconnect()} disabled={locked}>{tr("Ngắt kết nối","Disconnect")}</Button>}
          {codexMode(agent)&&ready&&<Button variant="outline" size="sm" onClick={()=>void testConnection()} disabled={locked}>{tr("Kiểm tra kết nối","Test connection")}</Button>}
          <Button variant={ready?"outline":"default"} size="sm" onClick={()=>void connect()} disabled={locked||checking||!status||(!oauth&&!cli?.installed)}>{authBusy?<LoaderCircle className="animate-spin"/>:null}{oauth?(status?.openai.connected?tr("Kết nối lại","Reconnect"):"Continue with ChatGPT"):(cli?.authenticated===true?tr("Đăng nhập lại","Sign in again"):tr("Đăng nhập CLI","Sign in with CLI"))}</Button>
          <Button variant="ghost" size="icon" onClick={()=>void refreshConnection()} disabled={busy||checking} aria-label={tr("Kiểm tra lại","Refresh")} title={tr("Kiểm tra lại","Refresh")}><RefreshCw className={checking?"animate-spin":""}/></Button>
        </div>
      </div>
      {offline?<div className={styles.notice}><CircleAlert size={18}/><div><strong>{tr("Backend Go chưa sẵn sàng","Go backend is not available")}</strong><p>{tr("Chạy lệnh sau tại thư mục gốc repo, sau đó bấm kiểm tra lại. Không cần mở trang agent khác.","Run this command in the repository root, then refresh. No separate agent page is needed.")}</p><div className={styles.command}><code>cd backend && go run ./cmd/api</code><Button variant="ghost" size="sm" onClick={async()=>{try {await navigator.clipboard.writeText("cd backend && go run ./cmd/api");setCopied(true);}catch{setError(tr("Không thể sao chép.","Unable to copy."));}}}>{copied?<Check/>:<Clipboard/>}{tr(copied?"Đã sao chép":"Sao chép",copied?"Copied":"Copy")}</Button></div></div></div>
      : checking&&!status?<p className={styles.hint}>{tr("Đang tìm các CLI đã cài trên máy…","Looking for installed local CLIs…")}</p>
      : <div className={styles.connectionDetails}>
          {!cli?.installed&&<p className={styles.hint}>{tr("Cài","Install")} {oauth?"Codex CLI":selected.label} {tr("trên máy rồi kiểm tra lại.","on your computer and refresh.")}</p>}
          {oauth&&status?.openai.email&&<p className={styles.hint}>{status.openai.email}{!status.openai.planEnabled?" · "+tr("Chưa cấp quyền dùng gói","Plan permission missing"):""}</p>}
          {oauth&&status?.openai.lastAuthError&&<p className={styles.errorText}>{status.openai.lastAuthError.message} ({status.openai.lastAuthError.code})</p>}
          {oauth&&status?.openai.connected&&<Button variant="ghost" size="sm" onClick={()=>void connect(true)} disabled={locked}>{tr("Đổi tài khoản / workspace","Switch account / workspace")}</Button>}
          {loginNote&&<p className={styles.hint}>{loginNote}</p>}
          {!oauth&&cli?.installed&&cli.authenticated!==true&&<div className={styles.manual}><code>{agent==="gemini"?"gemini":cli.loginCommand}</code><span>{agent==="gemini"?tr("Chọn Sign in with Google trong CLI.","Choose Sign in with Google in the CLI."):tr("Lệnh đăng nhập dự phòng","Fallback sign-in command")}</span></div>}
        </div>}
    </section>
    <section className={styles.chat} aria-label={tr("Cuộc trò chuyện AI","AI conversation")}>
      <div className={styles.chatHeader}><div className={styles.chatName}><Bot size={19}/><strong>{tr("Cuộc trò chuyện","Conversation")}</strong></div><span className={styles.context}>{skill==="none"?tr("Không dùng skill","No app skill"):tr("Template & skill local","Local template & skill")}</span></div>
      {connectionTransition&&<div className={styles.connectionTransition}><CircleAlert size={15}/><span>{tr("Đang dùng kết nối đã chọn. Tin nhắn sẽ tiếp tục cùng hội thoại InfoCraft; lịch sử hiển thị được dùng làm ngữ cảnh nếu cần một thread riêng cho kết nối này.","Using the selected connection. This InfoCraft conversation continues; its visible history is used as context if this connection needs a separate native thread.")}</span></div>}
      <div ref={transcriptRef} className={styles.transcript} aria-live="polite" onLoadCapture={scrollToTail} onScroll={event=>{
        const transcript=event.currentTarget;
        followTail.current=transcript.scrollHeight-transcript.scrollTop-transcript.clientHeight<=64;
      }}>
        {!messages.length&&!pending?<div className={styles.empty}><div className={styles.emptyIcon}><Sparkles size={29}/></div><h2>{tr("Hôm nay bạn muốn tạo gì?","What would you like to create?")}</h2><p>{tr("Hãy mô tả chủ đề infographic. Agent sẽ sử dụng template và skill của InfoCraft để gợi ý thiết kế.","Describe an infographic topic. The agent will use InfoCraft templates and skills to suggest a design.")}</p>
          <div className={styles.suggestions}>{[tr("Tạo infographic quy trình sản xuất cacao","Create an infographic about cacao production"),tr("So sánh các loại AI Agent","Compare types of AI agents"),tr("Gợi ý bố cục cho một infographic timeline","Suggest a layout for a timeline infographic")].map(s=><button key={s} type="button" disabled={locked} onClick={()=>{setPrompt(s);inputRef.current?.focus();}}>{s}<ArrowUp size={15}/></button>)}</div>
        </div>:null}
        {messages.map((message,i)=><div key={i} className={message.role==="user"?styles.userMessage:styles.assistantMessage}>
          <span className={styles.messageRole}>{message.role==="user"?tr("Bạn","You"):providers.find(p=>p.id===message.agent)?.label||"Agent"}</span>
          <div className={styles.bubble}><ChatText text={message.content} files={allFiles} chatId={chatId} onPreview={setPreview}/></div>
          {message.role==="assistant"&&message.artifacts?.length?<InlineArtifacts chatId={chatId} files={message.artifacts} onPreview={setPreview} tr={tr}/>:null}
          {message.warnings?.map((warning,j)=><p key={j} className={styles.exportWarning}>{warning}</p>)}
        </div>)}
        {!pending&&lastPartial&&<div className={styles.assistantMessage}><span className={styles.messageRole}>{tr("Lượt trước chưa hoàn thành","Previous incomplete turn")}</span><details className={styles.bubble}><summary>{tr("Xem nội dung đã lưu","View saved partial response")}</summary><ChatText text={lastPartial} files={allFiles} chatId={chatId} onPreview={setPreview}/></details></div>}
        {pending&&<><div className={styles.userMessage}><span className={styles.messageRole}>{tr("Bạn","You")}</span><div className={styles.bubble}><ChatText text={pending.prompt} files={allFiles} chatId={chatId} onPreview={setPreview}/></div></div><div className={styles.assistantMessage}><span className={styles.messageRole}>{selected.label}</span><div className={styles.bubble}>{pending.text?<ChatText text={pending.text} files={allFiles} chatId={chatId} onPreview={setPreview}/>:<span className={styles.processing}><LoaderCircle size={17} className="animate-spin"/>{pending.status}</span>}</div>
          {Object.values(pending.tools).map(tool=><div key={tool.id} className={styles.tool}>{tool.state==="completed"?<Check size={14}/>:tool.state==="failed"?<CircleAlert size={14}/>:<LoaderCircle size={14} className="animate-spin"/>}{tool.name}{tool.detail?" · "+tool.detail:""}</div>)}
          {!!pending.plan.length&&<ul className={styles.plan}>{pending.plan.map((step,i)=><li key={i}>{step.status}: {step.step}</li>)}</ul>}{pending.usage&&<small className={styles.hint}>{pending.usage}</small>}
        </div></>}

      </div>
      {error&&<div className={styles.chatError} role="alert"><CircleAlert size={17}/><span>{error}</span>{resumeProblem&&canSend&&<Button type="button" variant="outline" size="sm" onClick={()=>void send(undefined,true)}>{tr("Tiếp tục bằng thread mới","Continue in new native thread")}</Button>}<Button type="button" variant="ghost" size="icon" onClick={()=>setError("")} aria-label={tr("Đóng lỗi","Dismiss error")}><X/></Button></div>}
      {codexMode(agent)&&status&&<div className={styles.workspace}>
        <button type="button" onClick={()=>setWorkspaceOpen(v=>!v)} aria-expanded={workspaceOpen}><FileImage size={17}/>{tr("Tệp & sản phẩm","Files & artifacts")} <span>{files.length}</span></button>
        {workspaceOpen&&<div className={styles.files}>{files.length===0?<p className={styles.hint}>{tr("Chưa có tệp.","No files yet.")}</p>:files.map(file=><div className={styles.file} key={file.path}>
          <button type="button" className={styles.filePreview} aria-label={tr("Xem sản phẩm ","View artifact ")+file.path} onClick={()=>setPreview(file)}>
            {file.kind==="image"?<ArtifactImage chatId={chatId} file={file}/>:<ArtifactIcon file={file}/>}
            <span title={file.path}>{file.path}<small>{(file.size/1024).toFixed(1)} KB</small></span>
          </button>
          <Button size="icon" variant="ghost" aria-label={tr("Tải tệp","Download file")+" "+file.path} onClick={()=>void downloadWorkspaceFile(chatId,file).catch(e=>setError(errorText(e)))}><FileDown/></Button>
        </div>)}</div>}
      </div>}
      <form className={styles.composer} onSubmit={send}>
        {!!attachments.length&&codexMode(agent)&&<div className={styles.attachments}>{attachments.map(path=><span key={path}>{path.split("/").at(-1)}<button type="button" aria-label={tr("Bỏ tệp","Remove attachment")} disabled={locked} onClick={()=>setAttachments(prev=>prev.filter(x=>x!==path))}><X size={13}/></button></span>)}</div>}
        <textarea ref={inputRef} value={prompt} onChange={e=>setPrompt(e.target.value)} onKeyDown={keyDown} aria-label={tr("Tin nhắn","Message")} placeholder={tr("Mô tả infographic bạn muốn tạo…","Describe the infographic you want to create…")} rows={1} disabled={busy}/>
        <div className={styles.composerBottom}><div className={styles.composerOptions}>
          {codexMode(agent)&&<><input ref={fileRef} type="file" multiple hidden onChange={e=>void upload(e.target.files)}/><Button type="button" variant="ghost" size="icon" aria-label={tr("Đính kèm tệp","Attach files")} disabled={!ready||locked} onClick={()=>fileRef.current?.click()}><Paperclip/></Button>
            <select aria-label="Model" value={chosenModel} disabled={locked||!modelOptions.length} onChange={e=>{setModel(e.target.value);setReasoning("default");setTier("default");}}>{modelOptions.map(item=><option key={item.id} value={item.id} disabled={item.enabled===false}>{item.label||item.name||item.id}</option>)}</select>
          </>}
          {agent==="codex"&&efforts.some(x=>x.id!=="default")&&<select aria-label="Reasoning" value={reasoning} onChange={e=>setReasoning(e.target.value)} disabled={locked}><option value="default">Reasoning: default</option>{efforts.filter(x=>x.id!=="default").map(x=><option key={x.id} value={x.id}>{x.label||x.id}</option>)}</select>}
          {agent==="codex"&&tiers.length>0&&<select aria-label="Speed" value={tier} onChange={e=>setTier(e.target.value)} disabled={locked}><option value="default">Speed: default</option>{tiers.filter(x=>x.id!=="default").map(x=><option key={x.id} value={x.id}>{x.label||x.id}</option>)}</select>}
          <select aria-label="Skill" value={skill} onChange={e=>setSkill(e.target.value)} disabled={locked}>{(status?.capabilities.skills||[{id:"infographic",label:"Infographic skill"},{id:"none",label:"No app skill"}]).map(x=><option key={x.id} value={x.id}>{x.label||x.id}</option>)}</select>
          {codexMode(agent)&&<select aria-label={tr("Chế độ tạo ảnh","Output mode")} value={outputMode} onChange={e=>setOutputMode(e.target.value as OutputMode)} disabled={locked} title={nativeImageAvailable?tr("Tự chọn, thiết kế vector hoặc imagegen của Codex","Auto, vector design, or native Codex imagegen"):tr("AI Image Generation cần Codex CLI app-server và workspace cho phép ghi","AI Image Generation requires Codex CLI app-server and a writable workspace")}>
            <option value="auto">Auto</option>
            <option value="vector">SVG/HTML</option>
            <option value="imagegen" disabled={!nativeImageAvailable}>AI Image Generation{!nativeImageAvailable?tr(" (chỉ Codex CLI)"," (Codex CLI only)"):""}</option>
          </select>}
        </div><div className={styles.sendActions}>{pending?<Button type="button" variant="outline" onClick={()=>void stop()}><Square/>{tr("Dừng","Stop")}</Button>:<Button type="submit" disabled={!canSend}><ArrowUp/>{tr("Gửi","Send")}</Button>}</div></div>
      </form>
      <div className={styles.footer}>{tr("Enter để gửi · Shift+Enter để xuống dòng","Enter to send · Shift+Enter for a new line")}</div>
    </section>
    {preview&&<ArtifactViewer key={chatId+":"+preview.path} chatId={chatId} file={preview} files={allFiles} onClose={()=>setPreview(null)} onRendered={renderedArtifact} tr={tr}/>}
  </main>;
}
