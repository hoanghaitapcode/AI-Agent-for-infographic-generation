import { createRoot } from "react-dom/client";
import { useDocumentPersistence } from "../../src/features/editor/hooks/useDocumentPersistence";
import { DocumentSaveToolbar } from "../../src/features/editor/components/DocumentSaveToolbar";
import "../../src/app/globals.css";

// Standalone test adapter, outside Next app routes. TV1 supplies the real canvas.
function TestEditor() {
  const project = new URLSearchParams(window.location.search).get("project") ?? "";
  const persistence = useDocumentPersistence(project);
  const title = persistence.draft?.elements.find((element) => element.kind === "text");
  return <main className="mx-auto max-w-3xl space-y-6 p-8">
    <h1 className="text-2xl font-semibold">Kiểm thử lưu tài liệu</h1>
    <p className="text-sm text-slate-600">Adapter kiểm thử của TV2; canvas và đăng nhập chờ TV1 tích hợp.</p>
    <DocumentSaveToolbar persistence={persistence} />
    <div className="space-y-2">
      <label htmlFor="test-title" className="font-medium">Tiêu đề</label>
      <textarea id="test-title" className="block w-full rounded-lg border border-slate-300 p-4 text-xl" rows={4}
        disabled={persistence.readOnly} value={title?.kind === "text" ? title.text : ""}
        onChange={(event) => {
          if (!persistence.draft) return;
          persistence.updateDraft({ ...persistence.draft,
            elements: persistence.draft.elements.map((element) => element.kind === "text" ? { ...element, text: event.target.value } : element),
          });
        }} />
    </div>
  </main>;
}

createRoot(document.getElementById("root")!).render(<TestEditor />);
