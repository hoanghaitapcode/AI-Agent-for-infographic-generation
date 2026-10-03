# Canvas Host & Adapter Contract (DocumentSpec v1)

> **Tài liệu Hợp đồng Kỹ thuật & Bàn giao giữa TV1 và TV2**
> Thuộc ticket **W2-TV1-02**, chuẩn bị tích hợp cho **W2-TV2-02** (`useDocumentPersistence` + `CanvasHost`).

---

## 1. Tổng quan & Trách nhiệm

- **TV1 (Owner):** Cung cấp Canvas Host component (`CanvasHost`) client-only và Adapter (`canvasAdapter`) chuyển đổi `DocumentSpec v1` thành các layer hiển thị tương tác, đảm bảo tính bất biến (`immutable`), bảo toàn `documentId`, `revision`, thứ tự layers, hỗ trợ font tiếng Việt, hình khối (`rectangle` với bo góc `cornerRadius`, `ellipse`, `line`), và ảnh giữ chỗ (`image placeholder` khi `assetId === null`).
- **TV2 (Consumer / Reviewer):** Sử dụng `CanvasHost` để cắm vào hook `useDocumentPersistence` và thanh công cụ `DocumentSaveToolbar` (trong ticket `W2-TV2-02`), kiểm soát việc lưu/tải dữ liệu qua backend API.

---

## 2. Đặc tả Dữ liệu DocumentSpec v1

Dữ liệu đầu vào và đầu ra tuân thủ nghiêm ngặt theo JSON Schema tại [document-spec.schema.json](schemas/document-spec.schema.json):

```typescript
export type DocumentSpec = {
  schemaVersion: 1;
  documentId: string; // UUID v4
  revision: number;   // Số nguyên dương (>= 1)
  canvas: {
    width: number;           // Mặc định: 1080
    height: number;          // Mặc định: 1440
    backgroundColor: string; // Mã màu hex (vd: #FFFFFF)
  };
  theme: {
    fontFamily: string;      // Vd: "Noto Sans"
    primaryColor: string;    // Vd: "#126B5E"
  };
  elements: DocumentElement[];
};
```

### Các loại phần tử (DocumentElement)
1. **`TextElement` (`kind: "text"`):**
   - Hỗ trợ tiếng Việt Unicode UTF-8 hoàn chỉnh.
   - Các role: `heading`, `body`, `label`, `caption`.
   - Style: `fontSize`, `fontWeight` (`"400" | "500" | "600" | "700"`), `color`, `textAlign` (`"left" | "center" | "right"`).
   - Chỉnh sửa: Double-click để sửa text trực tiếp khi `readOnly === false` và `locks.content === false`.
2. **`ShapeElement` (`kind: "shape"`):**
   - Hỗ trợ các `shapeType`: `"rectangle"` (hỗ trợ `cornerRadius`), `"ellipse"`, `"line"`.
   - Style: `fill`, `stroke`, `strokeWidth`.
3. **`ImageElement` (`kind: "image"`):**
   - Khi `assetId === null`: Render khung **Image Placeholder** trang nhã với viền nét đứt, biểu tượng ảnh và văn bản `altText`.
   - Khi `assetId !== null`: Render ảnh thật từ `/api/v1/assets/{assetId}` với chế độ co giãn `fit` (`"contain" | "cover" | "fill"`).

---

## 3. Giao diện CanvasHost Component (API Reference)

Được định nghĩa tại `frontend/src/features/editor/canvas/CanvasHost.tsx`:

### Props (`CanvasHostProps`)

| Tên Prop | Kiểu dữ liệu | Mặc định | Ý nghĩa & Hành vi |
|---|---|:---:|---|
| `spec` | `DocumentSpec` | *(Bắt buộc)* | Dữ liệu tài liệu DocumentSpec v1 (được coi là immutable). |
| `readOnly` | `boolean` | `false` | Nếu `true`, vô hiệu hóa toàn bộ việc chỉnh sửa text, kéo thả hay thay đổi thuộc tính. |
| `selectedId` | `string \| null` | `undefined` | ID của phần tử đang được chọn (hỗ trợ chế độ controlled). |
| `onSelectionChange` | `(id: string \| null) => void` | `undefined` | Callback phát ra khi người dùng click chọn phần tử hoặc click ra nền để hủy chọn. |
| `onChange` | `(nextSpec: DocumentSpec) => void` | `undefined` | Callback phát ra khi tài liệu thay đổi (ví dụ: sửa text). Trả về một **DocumentSpec mới hoàn toàn độc lập**. |
| `scale` | `number \| "fit"` | `"fit"` | Hệ số co giãn hiển thị. **Lưu ý:** Scale chỉ là biến đổi viewport CSS/SVG, không làm méo hoặc thay đổi hệ tọa độ gốc $1080 \times 1440$ px. |
| `className` | `string` | `""` | Tùy biến CSS class wrapper bên ngoài. |
| `assetBaseUrl` | `string` | `"/api/v1/assets"` | Đường dẫn gốc tải ảnh cho `ImageElement`. |

### Imperative Ref (`CanvasHostRef`)

Có thể truy cập thông qua `ref` React:

```typescript
const canvasRef = useRef<CanvasHostRef>(null);

// 1. Nạp spec mới vào canvas (tự động reset selection)
canvasRef.current?.load(newSpec);

// 2. Lấy spec hiện tại đang hiển thị
const currentSpec = canvasRef.current?.getSpec();

// 3. Lấy ID phần tử đang được chọn
const activeId = canvasRef.current?.getSelection();

// 4. Chọn hoặc hủy chọn một phần tử bằng code
canvasRef.current?.setSelection("title-01"); // hoặc null

// 5. Xuất canvas hiện tại thành HTMLCanvasElement (1080x1440 px chuẩn)
const htmlCanvas = await canvasRef.current?.exportToCanvas();
```

---

## 4. Các Ràng buộc Bất biến Cốt lõi (Invariants)

1. **Tính Bất biến (Immutability):**
   - `CanvasHost` và `canvasAdapter` tương thích 100% với `DocumentPersistence` của TV2 (vốn sử dụng `Object.freeze`).
   - Tuyệt đối không mutate object đầu vào. Mọi mutation đều trả về bản clone mới.
2. **Quy tắc Khóa (Locks Invariants):**
   - `locks.position === true`: Chặn thay đổi `frame.x`, `frame.y`, `frame.rotation`.
   - `locks.size === true`: Chặn thay đổi `frame.width`, `frame.height`.
   - `locks.content === true`: Chặn sửa text, đổi màu sắc/style, đổi hình khối hoặc asset ảnh.
   - Giao diện hiển thị badge khóa đỏ `🔒 [Vị trí / Kích thước / Nội dung]` trên selection overlay để cảnh báo người dùng.
3. **Bảo toàn Thứ tự Layers (Round-trip Fidelity):**
   - Vị trí của các phần tử trong mảng `elements` quyết định thứ tự z-index từ dưới lên trên.
   - Thao tác sửa đổi một phần tử bảo toàn tuyệt đối vị trí của phần tử đó và các phần tử khác trong mảng.
4. **Không serialize trực tiếp Fabric JSON:**
   - Hoàn toàn độc lập với serialization nội bộ của canvas runtime.
   - Cơ chế React declarative dọn dẹp sạch sẽ toàn bộ DOM và event listeners (`window.removeEventListener`) khi unmount. Không xảy ra hiện tượng duplicate canvas context hoặc leak listeners.

---

## 5. Hướng dẫn Tích hợp dành cho TV2 (`W2-TV2-02`)

Để nối `CanvasHost` với `useDocumentPersistence` và `DocumentSaveToolbar`, TV2 chỉ cần triển khai:

```tsx
import { useDocumentPersistence } from "@/features/editor/hooks/useDocumentPersistence";
import { DocumentSaveToolbar } from "@/features/editor/components/DocumentSaveToolbar";
import { CanvasHost } from "@/features/editor/canvas/CanvasHost";

export function EditorView({ projectId, api }: { projectId: string; api: DocumentAPI }) {
  const persistence = useDocumentPersistence(projectId, api);

  return (
    <div className="flex flex-col h-screen">
      {/* Thanh công cụ lưu tài liệu */}
      <DocumentSaveToolbar persistence={persistence} />

      {/* Canvas Host hiển thị và chỉnh sửa */}
      {persistence.draft && (
        <CanvasHost
          spec={persistence.draft}
          readOnly={persistence.readOnly}
          onChange={(nextSpec) => {
            // Cập nhật draft vào persistence store của TV2
            persistence.updateDraft(nextSpec);
          }}
        />
      )}
    </div>
  );
}
```

---

## 6. Hướng dẫn Chạy Thử Fixture Demo

TV2 có thể trực tiếp trải nghiệm và kiểm chứng giao diện:

1. **Chạy server frontend:**
   ```bash
   cd frontend
   npm run dev
   ```
2. **Mở trình duyệt:** Truy cập `http://localhost:3000/canvas-demo`
3. **Tại trang demo:**
   - Xem fixture chuẩn tiếng Việt: `"Quy trình thực hiện đồ án"`, panel bo góc 24px, image placeholder.
   - Thử bật/tắt checkbox `readOnly`: xác minh chế độ chặn chỉnh sửa.
   - Thử double-click vào text: gõ tiếng Việt có dấu, quan sát cập nhật realtime trong khung `DocumentSpec v1 (Realtime)`.
   - Thử click chọn phần tử hình khối: quan sát badge `🔒 Nội dung` do `locks.content: true`.
   - Click nút `Xuất Canvas (Export)`: tải file PNG được render trực tiếp từ tài liệu.
# Canvas adapter TV2 placeholder

`PlaceholderCanvas` là SVG + form sửa text tạm, thay thế qua prop `Canvas` của
EditorHost khi TV1 bàn giao. Props: spec immutable, readOnly, selectedId,
onSelect(elementId), onChange(nextSpec). Không mutate spec hoặc tự tăng revision.

Hiển thị text tiếng Việt, rectangle/ellipse/line theo thứ tự elements, frame,
rotation, opacity và style; ảnh luôn placeholder. Chọn layer bằng nút để thao tác
được bằng bàn phím. Sửa textarea chỉ thay text của element được chọn; content lock
và readOnly vô hiệu hóa chỉnh sửa. Không drag/resize/export; TV1 giữ quyền sở hữu
canvas chính thức. Props chỉ có dữ liệu/handler, không serialization Fabric.

EditorHost key theo projectId và dùng useDocumentPersistence. Parent phải guard
đổi project/sign-out nếu dirty; nút Về dự án hiện có xác nhận bỏ draft. Auth 401
không redirect. Shared fetch/CSRF thật có thể inject qua createDocumentAPI; transport
tạm nằm trong editor/api/authenticated-fetch.ts, không cấp identity hay token.

Routes: `/editor-demo` dùng fixture + localStorage/Web Locks; `/projects/[id]/edit`
dùng Go API qua same-origin với session thật khi TV1 nối xong. `/projects` hiện là
placeholder điều hướng, chưa list/create project. Demo không phải bằng chứng DB/auth.

Draft giữ trong memory; reload chỉ giữ nội dung đã save. Hai tab demo chung origin
có conflict khi cùng baseRevision. Web Locks yêu cầu browser có API này (Chrome
đang dùng để test). Không dùng dữ liệu demo làm project thật.
