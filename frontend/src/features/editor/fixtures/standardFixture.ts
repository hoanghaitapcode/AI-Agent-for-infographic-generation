import type { DocumentSpec } from "../types";

export const standardDocumentFixture: DocumentSpec = {
  schemaVersion: 1,
  documentId: "00000000-0000-0000-0000-000000000003",
  revision: 1,
  canvas: {
    width: 1080,
    height: 1440,
    backgroundColor: "#FFFFFF",
  },
  theme: {
    fontFamily: "Noto Sans",
    primaryColor: "#126B5E",
  },
  elements: [
    {
      id: "title-01",
      kind: "text",
      role: "heading",
      text: "Quy trình thực hiện đồ án",
      frame: {
        x: 80,
        y: 60,
        width: 920,
        height: 100,
        rotation: 0,
        opacity: 1,
      },
      style: {
        fontSize: 32,
        fontWeight: "600",
        color: "#1A1A2E",
        textAlign: "center",
      },
      locks: {
        position: false,
        size: false,
        content: false,
      },
    },
    {
      id: "panel-01",
      kind: "shape",
      shapeType: "rectangle",
      frame: {
        x: 80,
        y: 210,
        width: 920,
        height: 420,
        rotation: 0,
        opacity: 1,
      },
      style: {
        fill: "#E8F3F0",
        stroke: "#126B5E",
        strokeWidth: 2,
        cornerRadius: 24,
      },
      locks: {
        position: false,
        size: false,
        content: true,
      },
    },
    {
      id: "illustration-01",
      kind: "image",
      assetId: null,
      frame: {
        x: 640,
        y: 240,
        width: 300,
        height: 300,
        rotation: 0,
        opacity: 1,
      },
      fit: "contain",
      altText: "Minh họa quy trình thực hiện đồ án",
      locks: {
        position: false,
        size: false,
        content: false,
      },
    },
  ],
};
