"use client";

import React, { useRef, useState } from "react";
import { CanvasHost } from "../canvas/CanvasHost";
import type { CanvasHostRef } from "../canvas/types";
import { standardDocumentFixture } from "../fixtures/standardFixture";
import type { DocumentSpec } from "../types";

export function CanvasDemoView() {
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
    if (!canvasRef.current) return;
    try {
      logEvent("Exporting canvas to PNG...");
      const canvas = await canvasRef.current.exportToCanvas();
      const url = canvas.toDataURL("image/png");
      setExportUrl(url);
      logEvent(`Export success: ${canvas.width}x${canvas.height}px PNG generated`);
    } catch (err) {
      logEvent(`Export failed: ${err instanceof Error ? err.message : String(err)}`);
    }
  };

  const selectedElement = spec.elements.find((el) => el.id === selectedId);

  return (
    <div className="flex flex-col h-screen bg-slate-900 text-slate-100">
      {/* Top Navbar */}
      <header className="flex items-center justify-between px-6 py-3 bg-slate-800 border-b border-slate-700 shadow-md">
        <div className="flex items-center gap-3">
          <div className="w-8 h-8 rounded-lg bg-teal-600 flex items-center justify-center font-bold text-white shadow-sm">
            IC
          </div>
          <div>
            <h1 className="text-base font-bold text-slate-100 tracking-tight">
              InfoCraft Canvas Host Demo
            </h1>
            <p className="text-xs text-slate-400">
              Ticket W2-TV1-02 · Fixture DocumentSpec v1 · Interface handoff cho TV2
            </p>
          </div>
        </div>

        {/* Toolbar Controls */}
        <div className="flex items-center gap-3">
          {/* ReadOnly toggle */}
          <label className="flex items-center gap-2 text-xs font-medium cursor-pointer px-3 py-1.5 rounded-lg bg-slate-700 hover:bg-slate-600 transition-colors">
            <input
              type="checkbox"
              checked={readOnly}
              onChange={(e) => {
                setReadOnly(e.target.checked);
                logEvent(`readOnly set to: ${e.target.checked}`);
              }}
              className="accent-teal-500 rounded cursor-pointer"
            />
            <span>readOnly: <strong className={readOnly ? "text-amber-400" : "text-emerald-400"}>{readOnly ? "TRUE" : "FALSE"}</strong></span>
          </label>

          {/* Scale selector */}
          <div className="flex items-center gap-1 bg-slate-700 rounded-lg p-1 text-xs">
            <button
              onClick={() => setScale("fit")}
              className={`px-2 py-1 rounded transition-colors ${
                scale === "fit" ? "bg-teal-600 text-white font-semibold" : "text-slate-300 hover:text-white"
              }`}
            >
              Fit
            </button>
            <button
              onClick={() => setScale(0.5)}
              className={`px-2 py-1 rounded transition-colors ${
                scale === 0.5 ? "bg-teal-600 text-white font-semibold" : "text-slate-300 hover:text-white"
              }`}
            >
              50%
            </button>
            <button
              onClick={() => setScale(0.75)}
              className={`px-2 py-1 rounded transition-colors ${
                scale === 0.75 ? "bg-teal-600 text-white font-semibold" : "text-slate-300 hover:text-white"
              }`}
            >
              75%
            </button>
            <button
              onClick={() => setScale(1)}
              className={`px-2 py-1 rounded transition-colors ${
                scale === 1 ? "bg-teal-600 text-white font-semibold" : "text-slate-300 hover:text-white"
              }`}
            >
              100%
            </button>
          </div>

          {/* Reset button */}
          <button
            onClick={handleReset}
            className="px-3 py-1.5 text-xs font-medium rounded-lg bg-slate-700 hover:bg-slate-600 text-slate-200 transition-colors"
          >
            Nạp lại Fixture
          </button>

          {/* Export button */}
          <button
            onClick={handleExport}
            className="px-3 py-1.5 text-xs font-semibold rounded-lg bg-teal-600 hover:bg-teal-500 text-white transition-colors shadow-sm"
          >
            Xuất Canvas (Export)
          </button>
        </div>
      </header>

      {/* Main Content Workspace */}
      <div className="flex flex-1 overflow-hidden">
        {/* Canvas Host Center Viewport */}
        <main className="flex-1 overflow-auto bg-slate-950 p-6 flex flex-col items-center justify-center">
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
        <aside className="w-96 bg-slate-800 border-l border-slate-700 flex flex-col overflow-hidden text-xs">
          {/* Selected Element Header */}
          <div className="p-4 border-b border-slate-700 bg-slate-800/80">
            <div className="flex items-center justify-between mb-2">
              <span className="font-semibold text-slate-300 uppercase tracking-wider text-[11px]">
                Phần tử đang chọn
              </span>
              {selectedId ? (
                <span className="px-2 py-0.5 rounded bg-teal-900/60 text-teal-300 font-mono text-[11px] border border-teal-700">
                  {selectedId}
                </span>
              ) : (
                <span className="text-slate-500 italic text-[11px]">Không có</span>
              )}
            </div>

            {selectedElement ? (
              <div className="space-y-1.5 text-slate-300 bg-slate-900/50 p-2.5 rounded border border-slate-700/60 font-mono text-[11px]">
                <div><span className="text-slate-500">kind:</span> <span className="text-teal-400 font-semibold">{selectedElement.kind}</span></div>
                <div><span className="text-slate-500">tọa độ:</span> ({selectedElement.frame.x}, {selectedElement.frame.y}) · {selectedElement.frame.width}×{selectedElement.frame.height}</div>
                <div>
                  <span className="text-slate-500">locks:</span>{" "}
                  {selectedElement.locks.position && <span className="text-red-400 mr-1">🔒vị_trí</span>}
                  {selectedElement.locks.size && <span className="text-red-400 mr-1">🔒kích_thước</span>}
                  {selectedElement.locks.content && <span className="text-red-400">🔒nội_dung</span>}
                  {!selectedElement.locks.position && !selectedElement.locks.size && !selectedElement.locks.content && (
                    <span className="text-emerald-400">mở khóa</span>
                  )}
                </div>
                {selectedElement.kind === "text" && (
                  <div className="truncate"><span className="text-slate-500">text:</span> &quot;{selectedElement.text}&quot;</div>
                )}
                {selectedElement.kind === "shape" && (
                  <div><span className="text-slate-500">shapeType:</span> {selectedElement.shapeType} · fill: {selectedElement.style.fill}</div>
                )}
                {selectedElement.kind === "image" && (
                  <div><span className="text-slate-500">assetId:</span> {selectedElement.assetId ?? "null (placeholder)"}</div>
                )}
              </div>
            ) : (
              <p className="text-slate-400 text-[11px]">
                Click vào bất kỳ phần tử nào trên canvas để chọn và xem thuộc tính. Double-click vào text để sửa trực tiếp.
              </p>
            )}
          </div>

          {/* Event Log */}
          <div className="p-4 border-b border-slate-700 flex-1 flex flex-col min-h-[160px] overflow-hidden">
            <span className="font-semibold text-slate-300 uppercase tracking-wider text-[11px] mb-2">
              Event Log (onChange & Selection)
            </span>
            <div className="flex-1 overflow-auto bg-slate-950 p-2 rounded border border-slate-700/60 font-mono text-[10px] space-y-1">
              {events.length === 0 ? (
                <span className="text-slate-600 italic">Chưa có sự kiện nào...</span>
              ) : (
                events.map((ev, i) => (
                  <div key={i} className="text-slate-300 border-b border-slate-800/60 pb-0.5">
                    {ev}
                  </div>
                ))
              )}
            </div>
          </div>

          {/* Document Spec JSON Preview */}
          <div className="p-4 flex-1 flex flex-col min-h-[180px] overflow-hidden">
            <div className="flex items-center justify-between mb-2">
              <span className="font-semibold text-slate-300 uppercase tracking-wider text-[11px]">
                DocumentSpec v1 (Realtime)
              </span>
              <span className="text-[10px] text-slate-400">rev: {spec.revision}</span>
            </div>
            <pre className="flex-1 overflow-auto bg-slate-950 p-2.5 rounded border border-slate-700/60 font-mono text-[10px] text-teal-300/90 leading-tight">
              {JSON.stringify(spec, null, 2)}
            </pre>
          </div>

          {/* Export Result Preview Modal / Link */}
          {exportUrl && (
            <div className="p-3 bg-teal-950 border-t border-teal-800 flex items-center justify-between">
              <span className="text-[11px] text-teal-300">Đã xuất PNG thành công!</span>
              <div className="flex items-center gap-2">
                <a
                  href={exportUrl}
                  download="infographic-export.png"
                  className="px-2.5 py-1 bg-teal-600 hover:bg-teal-500 text-white rounded text-[11px] font-semibold"
                >
                  Tải về PNG
                </a>
                <button
                  onClick={() => setExportUrl(null)}
                  className="text-slate-400 hover:text-white text-xs px-1"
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
