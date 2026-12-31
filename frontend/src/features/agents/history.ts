import { agentRequest, type AgentId, type DurableRun, type Message, type OutputMode, type WorkspaceFile } from "./client";

export type DisplayMessage=Message & {agent?:AgentId;artifacts?:WorkspaceFile[];warnings?:string[]};
export type SavedChat={
  id:string;agent:AgentId;model:string;reasoning:string;tier:string;skill:string;
  outputMode?:OutputMode;
  oauthConnectionId?:string;
  messages:DisplayMessage[];draft:string;attachments:string[];workspaceOpen:boolean;updatedAt:number;
  activeRun?:DurableRun;lastRun?:DurableRun;
};
export type ChatHistory={activeId:string;chats:SavedChat[]};
const prefix="infocraft.agent.history.v1:";
const agents:AgentId[]=["codex","gemini","claude","openai-oauth"];
const validId=(value:unknown):value is string=>typeof value==="string"&&/^[a-zA-Z0-9_-]{1,128}$/.test(value);
const validPath=(value:unknown):value is string=>typeof value==="string"&&value.length<=512&&!value.includes("\\")&&!value.includes(":")&&value.split("/").every(p=>p&&p!=="."&&p!=="..");
function object(value:unknown):value is Record<string,unknown>{return !!value&&typeof value==="object"&&!Array.isArray(value);}
function file(value:unknown):value is WorkspaceFile{
  return object(value)&&validPath(value.path)&&typeof value.size==="number"&&Number.isFinite(value.size)&&["image","html","file"].includes(String(value.kind));
}
function message(value:unknown):value is DisplayMessage{
  return object(value)&&["user","assistant"].includes(String(value.role))&&typeof value.content==="string"&&
    (value.agent===undefined||agents.includes(value.agent as AgentId))&&
    (value.artifacts===undefined||Array.isArray(value.artifacts)&&value.artifacts.every(file))&&
    (value.warnings===undefined||Array.isArray(value.warnings)&&value.warnings.every(w=>typeof w==="string"));
}
function savedChat(value:unknown):value is SavedChat{
  return object(value)&&validId(value.id)&&agents.includes(value.agent as AgentId)&&
    (value.outputMode===undefined||["auto","vector","imagegen"].includes(String(value.outputMode)))&&
    (value.oauthConnectionId===undefined||typeof value.oauthConnectionId==="string"&&/^[a-f0-9]{64}$/.test(value.oauthConnectionId))&&
    ["model","reasoning","tier","skill","draft"].every(key=>typeof value[key]==="string")&&
    Array.isArray(value.messages)&&value.messages.every(message)&&Array.isArray(value.attachments)&&value.attachments.every(validPath)&&
    typeof value.workspaceOpen==="boolean"&&typeof value.updatedAt==="number"&&Number.isFinite(value.updatedAt);
}
export function hasContent(chat:SavedChat){return chat.messages.length>0||Boolean(chat.draft.trim())||chat.attachments.length>0;}
export function chatTitle(chat:SavedChat){
  const title=chat.messages.find(m=>m.role==="user")?.content||chat.draft;
  return title.split("\n")[0].trim().slice(0,90);
}
export function readHistory(userId:string,storage?:Storage):ChatHistory|null{
  try{
    const raw=(storage??localStorage).getItem(prefix+userId);if(!raw)return null;
    const value:unknown=JSON.parse(raw);
    if(!object(value)||!validId(value.activeId)||!Array.isArray(value.chats))return null;
    const chats=value.chats.filter(savedChat).sort((a,b)=>Number(b.id===value.activeId)-Number(a.id===value.activeId)||b.updatedAt-a.updatedAt);
    return {activeId:value.activeId,chats};
  }catch{return null;}
}
export function writeHistory(userId:string,history:ChatHistory,storage?:Storage){
  // Text/metadata only, no provider credentials or base64 artifact bytes.
  // Do not silently evict conversations if the browser quota is reached.
  try{
    const store=storage??localStorage;
    const previous=readHistory(userId,store);
    const chats=Array.from(new Map([...(previous?.chats??[]),...history.chats].map(c=>[c.id,c])).values()).filter(c=>c.id===history.activeId||hasContent(c));
    // Preserve other tabs' conversations without resurrecting duplicate IDs.
    store.setItem(prefix+userId,JSON.stringify({...history,chats}));return true;
  }catch{return false;}
}

/** Old browser data is imported only when the DB has no matching chat ID.
 * Leave the old key untouched as a backup. The Go backend is authoritative. */
export async function loadServerHistory(userId:string,signal:AbortSignal):Promise<ChatHistory>{
  const read=async()=>{
    const value=await agentRequest<ChatHistory>("/api/history",undefined,signal);
    if(!object(value)||typeof value.activeId!=="string"||!Array.isArray(value.chats)||!value.chats.every(savedChat))throw new Error("Invalid local agent history response.");
    return value;
  };
  let remote=await read();
  const local=readHistory(userId);
  if(local){
    const saved=new Set(remote.chats.map(c=>c.id));
    const missing=local.chats.filter(c=>!saved.has(c.id));
    for(const c of missing){
      signal.throwIfAborted();
      await agentRequest("/api/history/import",{chat:c,active:local.activeId===c.id},signal);
    }
    if(missing.length)remote=await read();
  }
  return remote;
}
export function historySettings(chat:SavedChat){
  const {messages:_messages,activeRun:_activeRun,lastRun:_lastRun,...settings}=chat;
  return settings;
}
export async function saveServerHistory(chat:SavedChat,signal?:AbortSignal){
  await agentRequest("/api/history/save",{chat:historySettings(chat),expectedCount:chat.messages.length},signal);
}
