export type Frame = {
  x: number; y: number; width: number; height: number;
  rotation?: number; opacity?: number;
};
export type Locks = { position: boolean; size: boolean; content: boolean };
type BaseElement = { id: string; frame: Frame; locks: Locks };
export type TextElement = BaseElement & {
  kind: "text";
  role: "heading" | "body" | "label" | "caption";
  text: string;
  style: { fontSize: number; fontWeight: "400" | "500" | "600" | "700"; color: string; textAlign: "left" | "center" | "right" };
};
export type ShapeElement = BaseElement & {
  kind: "shape";
  shapeType: "rectangle" | "ellipse" | "line";
  style: { fill: string; stroke: string; strokeWidth: number; cornerRadius?: number };
};
export type ImageElement = BaseElement & {
  kind: "image"; assetId: string | null; imageVersionId?: string; fit: "contain" | "cover" | "fill"; altText: string;
};
export type DocumentElement = TextElement | ShapeElement | ImageElement;
export type DocumentSpec = {
  schemaVersion: 1;
  documentId: string;
  revision: number;
  canvas: { width: number; height: number; backgroundColor: string };
  theme: { fontFamily: string; primaryColor: string };
  elements: DocumentElement[];
};
