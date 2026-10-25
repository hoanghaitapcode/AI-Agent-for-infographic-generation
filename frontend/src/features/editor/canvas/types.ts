import type { DocumentSpec } from "../types";

export type CanvasProps = {
  spec: DocumentSpec;
  readOnly: boolean;
  selectedId: string | null;
  onSelectionChange: (id: string | null) => void;
  onChange: (spec: DocumentSpec) => void;
};

export interface CanvasHostProps {
  /**
   * The DocumentSpec v1 data to render. Treated as immutable.
   */
  spec: DocumentSpec;

  /**
   * When true, all editing, text change, dragging, and resizing are disabled.
   */
  readOnly?: boolean;

  /**
   * Currently selected element ID, or null if nothing is selected.
   */
  selectedId?: string | null;

  /**
   * Callback invoked when element selection changes.
   */
  onSelectionChange?: (elementId: string | null) => void;

  /**
   * Callback invoked when a user mutates the document (e.g., edits text).
   * Emits a new immutable DocumentSpec without mutating the original.
   */
  onChange?: (nextSpec: DocumentSpec) => void;

  /**
   * Display scale mode: "fit" (fit container) or a numeric scale factor (e.g., 0.5, 1).
   * Note: Scaling is visual only and never mutates document coordinates.
   */
  scale?: number | "fit";

  /**
   * Optional CSS class name for the outer canvas container.
   */
  className?: string;

  /**
   * Optional custom asset URL resolver.
   */
  assetBaseUrl?: string;
}

export interface CanvasHostRef {
  /**
   * Get the current active DocumentSpec.
   */
  getSpec: () => DocumentSpec;

  /**
   * Get the ID of the currently selected element, or null.
   */
  getSelection: () => string | null;

  /**
   * Programmatically change selection.
   */
  setSelection: (elementId: string | null) => void;

  /**
   * Export the current document to an HTMLCanvasElement (1080x1440).
   */
  exportToCanvas: () => Promise<HTMLCanvasElement>;
}
