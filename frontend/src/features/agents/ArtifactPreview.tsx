"use client";

import * as Dialog from "@radix-ui/react-dialog";
import { Download, Expand, FileCode2, FileImage, FileText, LoaderCircle, X } from "lucide-react";
import { useState, type ReactNode } from "react";
import { Button } from "@/components/ui/button";
import { APP_THEME_CLASS } from "@/lib/constants/ui";
import { exportWorkspacePng, downloadWorkspaceFile, workspaceFileUrl, visibleWorkspaceFile, type WorkspaceFile } from "./client";
import styles from "./AgentChat.module.css";

type Translate=(vi:string,en:string)=>string;
export function ArtifactImage({chatId,file,className}:{chatId:string;file:WorkspaceFile;className?:string}){
  // eslint-disable-next-line @next/next/no-img-element -- authenticated same-origin workspace artifact.
  return <img className={className} src={workspaceFileUrl(chatId,file.path,true,file.modifiedAt)} alt={file.path} loading="eager"/>;
}
export function ArtifactIcon({file}:{file:WorkspaceFile}){
  return file.kind==="image"?<FileImage size={22}/>:file.kind==="html"?<FileCode2 size={22}/>:<FileText size={22}/>;
}
export function visualArtifacts(files:WorkspaceFile[]){
  files=files.filter(f=>visibleWorkspaceFile(f.path));
  const pngs=files.filter(f=>/\.png$/i.test(f.path));
  return files.filter(f=>!(f.kind==="html"||/\.svg$/i.test(f.path))||!pngs.some(p=>p.sourcePath===f.path||p.path.replace(/\.png$/i,"")===f.path.replace(/\.[^.]+$/,"")));
}
export function referencedFile(target:string,files:WorkspaceFile[],chatId:string){
  let value=target.trim().replace(/^<|>$/g,"").replace(/\\/g,"/");
  try{value=decodeURIComponent(value);}catch{/* Keep literal path. */}
  return files.find(f=>value===f.path||value.endsWith("/workspaces/"+chatId+"/"+f.path));
}
export function ChatText({text,files,chatId,onPreview}:{text:string;files:WorkspaceFile[];chatId:string;onPreview:(file:WorkspaceFile)=>void}){
  const nodes:ReactNode[]=[];let at=0;
  const pattern=/\[([^\]\n]+)\]\((<[^>\n]+>|[^)\n]+)\)|https?:\/\/[^\s<>"]+/g;
  for(const match of text.matchAll(pattern)){
    const index=match.index??0;
    nodes.push(text.slice(at,index));at=index+match[0].length;
    const label=match[1]??match[0],target=match[2]??match[0],file=referencedFile(target,files,chatId);
    if(file)nodes.push(<button type="button" className={styles.artifactLink} key={index} onClick={()=>onPreview(file)}>{label}</button>);
    else if(/^https?:\/\//i.test(target))nodes.push(<a href={target.replace(/[),.]+$/,"")} key={index} target="_blank" rel="noopener noreferrer">{label}</a>);
    else nodes.push(match[0]);
  }
  nodes.push(text.slice(at));
  return <div className={styles.messageText}>{nodes}</div>;
}
export function InlineArtifacts({chatId,files,onPreview,tr}:{chatId:string;files:WorkspaceFile[];onPreview:(file:WorkspaceFile)=>void;tr:Translate}){
  const visible=visualArtifacts(files);
  if(!visible.length)return null;
  return <div className={styles.inlineArtifacts}>{visible.map(file=><button type="button" key={file.path} onClick={()=>onPreview(file)} className={file.kind==="image"?styles.inlineImage:styles.inlineDocument} aria-label={tr("Xem sản phẩm ","View artifact ")+file.path}>
    {file.kind==="image"?<ArtifactImage chatId={chatId} file={file}/>:<ArtifactIcon file={file}/>}
    <span>{file.path.split("/").at(-1)}<Expand size={15}/></span>
  </button>)}</div>;
}
export function ArtifactViewer({chatId,file,files,onClose,onRendered,tr}:{chatId:string;file:WorkspaceFile;files:WorkspaceFile[];onClose:()=>void;onRendered:(file:WorkspaceFile)=>void;tr:Translate}){
  const [rendered,setRendered]=useState<WorkspaceFile|null>(()=>files.find(f=>/\.png$/i.test(f.path)&&(f.sourcePath===file.path||f.path.replace(/\.png$/i,"")===file.path.replace(/\.[^.]+$/,""))&&f.path!==file.path)??null);
  const [actual,setActual]=useState(false);
  const [rendering,setRendering]=useState(false);
  const [error,setError]=useState("");
  const image=rendered??(file.kind==="image"?file:null);
  async function renderPng(){
    setRendering(true);setError("");
    try{const result=await exportWorkspacePng(chatId,file);setRendered(result);onRendered(result);}
    catch(e){setError(e instanceof Error?e.message:tr("Không xuất được PNG.","Unable to export PNG."));}finally{setRendering(false);}
  }
  async function download(target:WorkspaceFile){try{await downloadWorkspaceFile(chatId,target);}catch(e){setError(e instanceof Error?e.message:tr("Không tải được tệp.","Unable to download file."));}}
  return <Dialog.Root open onOpenChange={next=>{if(!next)onClose();}}>
    <Dialog.Portal>
      <Dialog.Overlay className={styles.viewerOverlay}/>
      <Dialog.Content className={APP_THEME_CLASS+" "+styles.viewer}>
        <header className={styles.viewerHeader}>
          <div><Dialog.Title>{file.path.split("/").at(-1)}</Dialog.Title><Dialog.Description>{file.path} · {(file.size/1024).toFixed(1)} KB</Dialog.Description></div>
          <div className={styles.viewerActions}>
            {image&&<Button size="sm" variant="outline" onClick={()=>setActual(v=>!v)}>{actual?tr("Vừa màn hình","Fit to screen"):tr("100%","100%")}</Button>}
            {/\.(svg|html?)$/i.test(file.path)&&!rendered&&<Button size="sm" variant="outline" disabled={rendering} onClick={()=>void renderPng()}>{rendering?<LoaderCircle className="animate-spin"/>:null}{tr("Xuất PNG","Export PNG")}</Button>}
            <Button size="sm" variant="outline" onClick={()=>void download(rendered??file)}><Download/>{tr("Tải xuống","Download")}</Button>
            {rendered&&rendered.path!==file.path&&<Button size="sm" variant="ghost" onClick={()=>void download(file)}>{tr("Tệp nguồn","Source")}</Button>}
            <Dialog.Close asChild><Button size="icon" variant="ghost" aria-label={tr("Đóng xem trước","Close preview")}><X/></Button></Dialog.Close>
          </div>
        </header>
        {error&&<p className={styles.viewerError} role="alert">{error}</p>}
        <div className={styles.viewerCanvas} data-actual={actual}>
          {image?<ArtifactImage chatId={chatId} file={image}/>:file.kind==="html"?<iframe title={tr("Xem thiết kế HTML","HTML artifact preview")} className={styles.htmlPreview} sandbox="" referrerPolicy="origin" src={workspaceFileUrl(chatId,file.path,true,file.modifiedAt)}/>:<div className={styles.viewerEmpty}><ArtifactIcon file={file}/>
            <p>{tr("Định dạng này chưa hỗ trợ xem trước trực tiếp.","Inline preview is not available for this file format.")}</p>
            <Button onClick={()=>void download(file)}><Download/>{tr("Tải xuống","Download")}</Button>
          </div>}
        </div>
      </Dialog.Content>
    </Dialog.Portal>
  </Dialog.Root>;
}
