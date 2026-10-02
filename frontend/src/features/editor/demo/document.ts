import type { DocumentSpec } from "../types";

export const demoDocument: DocumentSpec = {
  schemaVersion: 1, documentId: "00000000-0000-0000-0000-000000000003", revision: 1,
  canvas: { width: 1080, height: 1440, backgroundColor: "#F5F7F2" },
  theme: { fontFamily: "Noto Sans", primaryColor: "#126B5E" },
  elements: [
    { id: "panel-01", kind: "shape", shapeType: "rectangle", frame: { x: 70, y: 70, width: 940, height: 500 },
      style: { fill: "#126B5E", stroke: "#126B5E", strokeWidth: 0, cornerRadius: 32 },
      locks: { position: true, size: true, content: true } },
    { id: "title-01", kind: "text", role: "heading", text: "Từ ý tưởng đến infographic",
      frame: { x: 120, y: 140, width: 800, height: 240 },
      style: { fontSize: 68, fontWeight: "700", color: "#FFFFFF", textAlign: "left" },
      locks: { position: false, size: false, content: false } },
    { id: "steps-01", kind: "text", role: "body", text: "01  Chọn thông điệp\n\n02  Sắp xếp nội dung\n\n03  Thiết kế bố cục\n\n04  Kiểm tra và chia sẻ",
      frame: { x: 120, y: 660, width: 820, height: 630 },
      style: { fontSize: 38, fontWeight: "600", color: "#126B5E", textAlign: "left" },
      locks: { position: false, size: false, content: false } },
  ],
};
