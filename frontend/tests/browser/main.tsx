import { createRoot } from "react-dom/client";
import { ConnectedEditor } from "../../src/features/editor/components/ConnectedEditor";
import "../../src/app/globals.css";

// Uses the product editor host with the replaceable TV2 canvas placeholder.
function TestEditor() {
  const project = new URLSearchParams(window.location.search).get("project") ?? "";
  return <ConnectedEditor projectId={project} />;
}

createRoot(document.getElementById("root")!).render(<TestEditor />);
