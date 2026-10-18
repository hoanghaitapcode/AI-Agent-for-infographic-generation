"use client";

import React, { useEffect, useRef, useState } from "react";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";
import { useToast } from "@/components/ui/toast";
import { CanvasHost } from "../canvas/CanvasHost";
import type { CanvasHostRef } from "../canvas/types";
import { standardDocumentFixture } from "../fixtures/standardFixture";
import type { DocumentSpec } from "../types";

export function CanvasDemoView() {
  const notify = useToast();
  const exporting = useRef(false);
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  const [exportPending, setExportPending] = useState(false);
  const canvasRef = useRef<CanvasHostRef>(null);
  const [spec, setSpec] = useState<DocumentSpec>(standardDocumentFixture);
  const [readOnly, setReadOnly] = useState<boolean>(false);
  const [selectedId, setSelectedId] = useState<string | null>(null);
  const [scale, setScale] = useState<number | "fit">("fit");
  const [events, setEvents] = useState<string[]>([]);
  const [exportUrl, setExportUrl] = useState<string | null>(null);

  const logEvent = (msg: string) => {
    const time = new Date().toLocaleTimeString();
    setEvents((prev) => [`[${time}] ${msg}`, ...prev.slice(0, 19)]);
  };

  const handleChange = (nextSpec: DocumentSpec) => {
    setSpec(nextSpec);
    logEvent(
      `onChange: Spec updated (doc: ${nextSpec.documentId.slice(0, 8)}..., rev: ${nextSpec.revision}, elements: ${nextSpec.elements.length})`
    );
  };

  const handleSelectionChange = (id: string | null) => {
    setSelectedId(id);
    logEvent(`onSelectionChange: ${id ? `selected "${id}"` : "cleared selection"}`);
  };

  const handleReset = () => {
    setSpec(standardDocumentFixture);
    canvasRef.current?.load(standardDocumentFixture);
    setSelectedId(null);
    logEvent("Reset spec back to initial standard fixture");
  };

  const handleExport = async () => {
    if (!canvasRef.current || exporting.current) return;
    exporting.current = true;
    setExportPending(true);
    try {
      logEvent("Exporting canvas to PNG...");
      const canvas = await canvasRef.current.exportToCanvas();
      if (!mounted.current) return;
      const url = canvas.toDataURL("image/png");
      setExportUrl(url);
      notify({ id: "canvas-export", kind: "success", message: "notifications.exportReady" });
      logEvent(`Export success: ${canvas.width}x${canvas.height}px PNG generated`);
    } catch (err) {
      if (!mounted.current) return;
      logEvent(`Export failed: ${err instanceof Error ? err.message : String(err)}`);
      notify({ id: "canvas-export", kind: "error", message: "notifications.exportFailed" });
    } finally {
      exporting.current = false;
      if (mounted.current) setExportPending(false);
    }
  };

  const selectedElement = spec.elements.find((el) => el.id === selectedId);

  return (
    <div className="flex flex-col h-screen bg-background text-foreground">
      {/* Top Navbar */}
      <header className="flex flex-wrap items-center justify-between gap-3 px-6 py-3 bg-card border-b border-border shadow-md">
        <div className="flex items-center gap-3">
          <div className="w-8 h-8 rounded-lg bg-primary flex items-center justify-center font-bold text-primary-foreground shadow-sm">
            IC
          </div>
          <div>
            <h1 className="text-base font-bold text-foreground tracking-tight">
              InfoCraft Canvas Host Demo
            </h1>
            <p className="text-xs text-muted-foreground">
              Ticket W2-TV1-02 · Fixture DocumentSpec v1 · Interface handoff cho TV2
            </p>
          </div>
        </div>

        {/* Toolbar Controls */}
        <div className="flex flex-wrap items-center gap-3">
          <ThemeSwitcher />
          {/* ReadOnly toggle */}
          <label className="flex items-center gap-2 text-xs font-medium cursor-pointer px-3 py-1.5 rounded-lg bg-secondary hover:bg-accent transition-colors">
            <input
              type="checkbox"
              checked={readOnly}
              onChange={(e) => {
                setReadOnly(e.target.checked);
                logEvent(`readOnly set to: ${e.target.checked}`);
              }}
              className="accent-primary rounded cursor-pointer"
            />
            <span>readOnly: <strong className={readOnly ? "text-warning" : "text-primary"}>{readOnly ? "TRUE" : "FALSE"}</strong></span>
          </label>

          {/* Scale selector */}
          <div className="flex items-center gap-1 bg-secondary rounded-lg p-1 text-xs">
            <button
              onClick={() => setScale("fit")}
              className={`px-2 py-1 rounded transition-colors ${
                scale === "fit" ? "bg-primary text-primary-foreground font-semibold" : "text-foreground hover:text-foreground"
              }`}
            >
              Fit
            </button>
            <button
              onClick={() => setScale(0.5)}
              className={`px-2 py-1 rounded transition-colors ${
                scale === 0.5 ? "bg-primary text-primary-foreground font-semibold" : "text-foreground hover:text-foreground"
              }`}
            >
              50%
            </button>
            <button
              onClick={() => setScale(0.75)}
              className={`px-2 py-1 rounded transition-colors ${
                scale === 0.75 ? "bg-primary text-primary-foreground font-semibold" : "text-foreground hover:text-foreground"
              }`}
            >
              75%
            </button>
            <button
              onClick={() => setScale(1)}
              className={`px-2 py-1 rounded transition-colors ${
                scale === 1 ? "bg-primary text-primary-foreground font-semibold" : "text-foreground hover:text-foreground"
              }`}
            >
              100%
            </button>
          </div>

          {/* Reset button */}
          <button
            onClick={handleReset}
            className="px-3 py-1.5 text-xs font-medium rounded-lg bg-secondary hover:bg-accent text-foreground transition-colors"
          >
            Nạp lại Fixture
          </button>

          {/* Export button */}
          <button
            onClick={handleExport}
            disabled={exportPending}
            className="px-3 py-1.5 text-xs font-semibold rounded-lg bg-primary hover:bg-primary/90 text-primary-foreground transition-colors shadow-sm disabled:opacity-50"
          >
            Xuất Canvas (Export)
          </button>
        </div>
      </header>

      {/* Main Content Workspace */}
      <div className="flex flex-1 overflow-hidden">
        {/* Canvas Host Center Viewport */}
        <main className="flex-1 overflow-auto bg-muted p-6 flex flex-col items-center justify-center">
          <div className="w-full h-full max-h-[85vh] flex items-center justify-center">
            <CanvasHost
              ref={canvasRef}
              spec={spec}
              readOnly={readOnly}
              selectedId={selectedId}
              onSelectionChange={handleSelectionChange}
              onChange={handleChange}
              scale={scale}
              className="w-full h-full"
            />
          </div>
        </main>

        {/* Right Inspection & Telemetry Sidebar */}
        <aside className="w-96 bg-card border-l border-border flex flex-col overflow-hidden text-xs">
          {/* Selected Element Header */}
          <div className="p-4 border-b border-border bg-card">
            <div className="flex items-center justify-between mb-2">
              <span className="font-semibold text-foreground uppercase tracking-wider text-[11px]">
                Phần tử đang chọn
              </span>
              {selectedId ? (
                <span className="px-2 py-0.5 rounded bg-accent text-primary font-mono text-[11px] border border-border">
                  {selectedId}
                </span>
              ) : (
                <span className="text-muted-foreground italic text-[11px]">Không có</span>
              )}
            </div>

            {selectedElement ? (
              <div className="space-y-1.5 text-foreground bg-muted p-2.5 rounded border border-border font-mono text-[11px]">
                <div><span className="text-muted-foreground">kind:</span> <span className="text-primary font-semibold">{selectedElement.kind}</span></div>
                <div><span className="text-muted-foreground">tọa độ:</span> ({selectedElement.frame.x}, {selectedElement.frame.y}) · {selectedElement.frame.width}×{selectedElement.frame.height}</div>
                <div>
                  <span className="text-muted-foreground">locks:</span>{" "}
                  {selectedElement.locks.position && <span className="text-destructive mr-1">🔒vị_trí</span>}
                  {selectedElement.locks.size && <span className="text-destructive mr-1">🔒kích_thước</span>}
                  {selectedElement.locks.content && <span className="text-destructive">🔒nội_dung</span>}
                  {!selectedElement.locks.position && !selectedElement.locks.size && !selectedElement.locks.content && (
                    <span className="text-primary">mở khóa</span>
                  )}
                </div>
                {selectedElement.kind === "text" && (
                  <div className="truncate"><span className="text-muted-foreground">text:</span> &quot;{selectedElement.text}&quot;</div>
                )}
                {selectedElement.kind === "shape" && (
                  <div><span className="text-muted-foreground">shapeType:</span> {selectedElement.shapeType} · fill: {selectedElement.style.fill}</div>
                )}
                {selectedElement.kind === "image" && (
                  <div><span className="text-muted-foreground">assetId:</span> {selectedElement.assetId ?? "null (placeholder)"}</div>
                )}
              </div>
            ) : (
              <p className="text-muted-foreground text-[11px]">
                Click vào bất kỳ phần tử nào trên canvas để chọn và xem thuộc tính. Double-click vào text để sửa trực tiếp.
              </p>
            )}
          </div>

          {/* Event Log */}
          <div className="p-4 border-b border-border flex-1 flex flex-col min-h-[160px] overflow-hidden">
            <span className="font-semibold text-foreground uppercase tracking-wider text-[11px] mb-2">
              Event Log (onChange & Selection)
            </span>
            <div className="flex-1 overflow-auto bg-muted p-2 rounded border border-border font-mono text-[10px] space-y-1">
              {events.length === 0 ? (
                <span className="text-muted-foreground italic">Chưa có sự kiện nào...</span>
              ) : (
                events.map((ev, i) => (
                  <div key={i} className="text-foreground border-b border-border pb-0.5">
                    {ev}
                  </div>
                ))
              )}
            </div>
          </div>

          {/* Document Spec JSON Preview */}
          <div className="p-4 flex-1 flex flex-col min-h-[180px] overflow-hidden">
            <div className="flex items-center justify-between mb-2">
              <span className="font-semibold text-foreground uppercase tracking-wider text-[11px]">
                DocumentSpec v1 (Realtime)
              </span>
              <span className="text-[10px] text-muted-foreground">rev: {spec.revision}</span>
            </div>
            <pre className="flex-1 overflow-auto bg-muted p-2.5 rounded border border-border font-mono text-[10px] text-primary leading-tight">
              {JSON.stringify(spec, null, 2)}
            </pre>
          </div>

          {/* Export Result Preview Modal / Link */}
          {exportUrl && (
            <div className="p-3 bg-accent border-t border-border flex items-center justify-between">
              <div className="flex items-center gap-2">
                <a
                  href={exportUrl}
                  download="infographic-export.png"
                  className="px-2.5 py-1 bg-primary hover:bg-primary/90 text-primary-foreground rounded text-[11px] font-semibold"
                >
                  Tải về PNG
                </a>
                <button
                  onClick={() => setExportUrl(null)}
                  className="text-muted-foreground hover:text-foreground text-xs px-1"
                >
                  ✕
                </button>
              </div>
            </div>
          )}
        </aside>
      </div>
    </div>
  );
}
