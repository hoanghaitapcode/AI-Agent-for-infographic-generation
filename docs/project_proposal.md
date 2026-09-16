# ĐỀ CƯƠNG ĐỒ ÁN TỐT NGHIỆP (THESIS PROPOSAL)
## ĐỀ TÀI: NGHIÊN CỨU VÀ XÂY DỰNG WEB AI AGENT SINH VÀ CHỈNH SỬA INFOGRAPHIC

---

## PHẦN 1: TỔNG QUAN ĐỀ TÀI

### 1.1. Lý do chọn đề tài
Sự bùng nổ của các mô hình sinh ảnh bằng AI (Generative AI) đã thay đổi hoàn toàn cách con người tạo ra các sản phẩm đồ họa. Tuy nhiên, các công cụ phổ biến hiện nay thường chỉ dừng lại ở việc sinh ảnh nguyên khối (Text-to-Image). Khi người dùng muốn tinh chỉnh một chi tiết nhỏ (như đổi màu một biểu tượng, sửa lại text) trên bức ảnh đã sinh, họ gặp rất nhiều khó khăn và thường làm hỏng bố cục ban đầu.

Đồ án này tập trung giải quyết **bài toán "Chỉnh sửa cục bộ" (Local Editing/Inpainting) và "Tương tác sâu" (Interactive Generation)** thông qua việc xây dựng một Web AI Agent. Thay vì tự huấn luyện mô hình (đòi hỏi tài nguyên khổng lồ), đồ án sẽ tập trung vào nghiên cứu **Prompt Engineering, Xử lý ảnh trên Frontend Canvas, và Điều phối luồng dữ liệu (Data Orchestration)** bằng cách tích hợp các API sinh ảnh tiên tiến từ nền tảng **GPTi2 store**.

### 1.2. Mục tiêu nghiên cứu và ứng dụng
- **Về lý thuyết:** Nghiên cứu các kỹ thuật Prompt Engineering, phân loại ý định người dùng (Intent Classification) và kỹ thuật thao tác ảnh trên HTML5 Canvas.
- **Về thực tiễn:** Xây dựng thành công một ứng dụng web (ReactJS + Golang) hoạt động như một AI Agent, cho phép người dùng:
  1. Nhập văn bản để tự động tạo Infographic.
  2. Dùng công cụ khoanh vùng, chọn lớp (Layer) trên trình duyệt để ra lệnh cho AI chỉnh sửa hoặc cắt ghép chính xác theo ý muốn.

---

## PHẦN 2: PHẠM VI ĐỒ ÁN VÀ TÍNH NĂNG CHÍNH

### 2.1. Phân hệ Tương tác Người dùng (Frontend - React)
- **Giao diện Trò chuyện (Chat-based UI):** Nơi người dùng nhập prompt bằng ngôn ngữ tự nhiên (tiếng Việt/tiếng Anh) để giao tiếp với AI Agent.
- **Không gian thao tác (Interactive Canvas):** Hiển thị Infographic được sinh ra. Hỗ trợ thao tác kéo thả, bôi đen (brush), khoanh vùng (bounding box) để người dùng chỉ định vật thể cần tương tác.

### 2.2. Phân hệ Xử lý Trung tâm (Backend - Golang)
- **Prompt Engineering Engine (Lõi hệ thống):** Chuyển đổi yêu cầu thô thành cấu trúc Prompt kỹ thuật, tự động tính toán token.
- **Điều phối GPTi2 API (Integration):** Kết nối HTTP Client với GPTi2 Store, quản lý luồng bất đồng bộ (Async Jobs), cơ chế chống trừ tiền trùng (Idempotency).

---

## PHẦN 3: KIẾN TRÚC HỆ THỐNG VÀ GIẢI PHÁP KỸ THUẬT

### 3.1. Sơ đồ Kiến trúc Hệ thống (Modular Monolith)
1. **Client Tier (ReactJS):** Quản lý trạng thái Canvas bằng Zustand, thao tác đồ họa với Fabric.js và kết nối WebSocket.
2. **Backend Server (Golang):** Trung tâm điều phối (Orchestrator). Nhận Request -> Giao tiếp DB -> Gọi Third-party API -> Trả kết quả qua WebSocket.
3. **AI Services (External):** 
   - GPTi2 store (Xử lý đồ họa nặng: `generations`, `edits`, `jobs`).

### 3.2. Thiết kế Cơ sở dữ liệu (PostgreSQL)
- **`users`**: Quản lý thông tin, số dư tín dụng (credits).
- **`workspaces`**: Lưu trữ các dự án thiết kế. (`id`, `user_id`, `title`, `created_at`, `updated_at`).
- **`image_assets`**: Lưu trữ các URL ảnh đã tải về Server nội bộ. (`id`, `workspace_id`, `local_path`, `original_gpti2_url`, `file_type`, `size_bytes`, `created_at`).
- **`canvas_layers`**: Lưu lại trạng thái từng layer trên Canvas. (`id`, `workspace_id`, `layer_type` [background|sticker|text], `image_asset_id`, `position_json`, `z_index`, `created_at`).
- **`edit_history`**: Lưu lịch sử mỗi hành động chỉnh sửa cho phép Undo/Redo. (`id`, `workspace_id`, `action_type`, `snapshot_json`, `created_at`).

---

## PHẦN 4: CHI TIẾT TÍCH HỢP CANVAS + API GPTi2 STORE (TECHNICAL IMPLEMENTATION)

Đây là phần lõi kỹ thuật của đồ án. Phần này trình bày cực kỳ chi tiết từng bước cài đặt, từ cách khởi tạo Canvas trên trình duyệt, cách người dùng thao tác trực quan, cho đến cách Backend Golang đóng gói dữ liệu và gọi đúng endpoint của GPTi2 Store.

---

### 4.1. Khởi tạo và Cài đặt Canvas tương tác (React + Fabric.js)

#### 4.1.1. Cài đặt thư viện và Khởi tạo Canvas
Fabric.js được cài qua npm (`npm install fabric`). Trong React component, Canvas được khởi tạo bên trong `useEffect` hook gắn với một phần tử `<canvas>` trong DOM:

```tsx
// Giả mã React Component — Khởi tạo Canvas
const CanvasEditor: React.FC = () => {
  const canvasRef = useRef<HTMLCanvasElement>(null);
  const [fabricCanvas, setFabricCanvas] = useState<fabric.Canvas | null>(null);

  useEffect(() => {
    if (canvasRef.current) {
      const canvas = new fabric.Canvas(canvasRef.current, {
        width: 1024,
        height: 1536,          // Tỷ lệ 2:3 — phù hợp Infographic dọc
        backgroundColor: '#f5f5f5',
        selection: true,       // Cho phép chọn các object
        preserveObjectStacking: true,  // Giữ thứ tự layer khi chọn
      });
      setFabricCanvas(canvas);
    }
    return () => { fabricCanvas?.dispose(); };
  }, []);

  return <canvas ref={canvasRef} />;
};
```

#### 4.1.2. Hệ thống Quản lý Layer (Layer Management)
Mỗi phần tử trên Canvas (ảnh nền Infographic, sticker, text box) là một **Object** trong Fabric.js, xếp chồng lên nhau theo thứ tự `z-index`. Hệ thống tổ chức Layer thành 3 tầng:

| Tầng (z-index) | Loại | Mô tả |
|---|---|---|
| 0 (dưới cùng) | `BackgroundLayer` | Bức Infographic gốc do AI sinh ra. Chiếm toàn bộ diện tích Canvas. |
| 1 → N | `StickerLayer` | Các icon, hình minh họa có nền trong suốt (PNG alpha). Người dùng có thể kéo thả, xoay, phóng to/thu nhỏ. |
| N+1 (trên cùng) | `TextLayer` | Các hộp văn bản do người dùng gõ trực tiếp (khắc phục lỗi chữ của AI). |

Khi người dùng nhấp chuột vào một Object trên Canvas, Fabric.js tự động hiện ra các điểm neo (Control Handles) để kéo góc phóng to/thu nhỏ, nút xoay, và có thể bấm Delete để xóa. Tất cả thao tác này đều hoạt động ngay trên trình duyệt mà không cần gọi API.

#### 4.1.3. Hệ thống Công cụ (Toolbar) trên React
Giao diện cung cấp một thanh công cụ gồm các chế độ thao tác, mỗi chế độ thay đổi hành vi của con trỏ chuột trên Canvas:

- **Chế độ "Di chuyển" (Select Mode):** Mặc định. Con trỏ chuột nhấp vào Layer nào thì chọn Layer đó, có thể kéo thả, phóng to.
- **Chế độ "Khoanh vùng" (Crop/Selection Mode):** Con trỏ chuột biến thành hình chữ thập (+). Người dùng nhấn giữ chuột và kéo để vẽ một hình chữ nhật (Bounding Box) trên Canvas. Tọa độ (x, y, width, height) của hình chữ nhật này sẽ được lưu vào State.
- **Chế độ "Vẽ tự do" (Free Drawing / Brush Mode):** Kích hoạt `canvas.isDrawingMode = true`. Người dùng dùng cọ tô lên các vùng bất kỳ. Nét vẽ có màu đỏ bán trong suốt (rgba(255,0,0,0.4)) để người dùng thấy rõ vùng đang tô mà vẫn nhìn được ảnh phía dưới.
- **Chế độ "Thêm chữ" (Text Mode):** Nhấp vào Canvas sẽ tạo một `fabric.Textbox` tại vị trí đó. Người dùng gõ chữ trực tiếp bằng bàn phím, chọn font, cỡ chữ, màu sắc.

---

### 4.2. Chức năng 1: Tạo Infographic mới từ văn bản (Text-to-Infographic)

#### Quy trình từng bước:

**Bước 1 — Người dùng nhập yêu cầu (React Chat UI):**
Người dùng gõ vào ô chat: *"Tạo infographic về 5 lợi ích của trí tuệ nhân tạo, phong cách hiện đại, tông màu xanh dương"*.

**Bước 2 — React gửi HTTP Request đến Backend Go:**
```json
POST /api/v1/workspace/{workspace_id}/generate
{
  "raw_prompt": "Tạo infographic về 5 lợi ích của trí tuệ nhân tạo, phong cách hiện đại, tông màu xanh dương",
  "desired_size": "3:4",
  "desired_quality": "medium"
}
```

**Bước 3 — Backend Go: Xử lý Prompt Engineering:**
Go nhận request, gọi module Prompt Engine nội bộ. Module này sẽ:
1. Dịch và cấu trúc lại prompt thô thành prompt kỹ thuật bằng tiếng Anh.
2. Thêm các chỉ dẫn thiết kế đồ họa (design directive) để ảnh sinh ra đúng phong cách Infographic.
3. Thêm các cụm từ loại trừ bằng lời (vì GPTi2 không hỗ trợ `negative_prompt`).

Kết quả Prompt sau khi tối ưu:
```
Một infographic chuyên nghiệp, bố cục dọc, liệt kê 5 lợi ích chính của trí tuệ nhân tạo.
Phong cách thiết kế hiện đại, phẳng (flat design), tông màu xanh dương chủ đạo.
Có tiêu đề lớn ở trên cùng, 5 mục được đánh số rõ ràng với biểu tượng minh họa cho mỗi mục.
Typography sạch sẽ, dễ đọc.
Không có người thật, không có ảnh chụp, không có chữ bị méo hay mờ.
```

**Bước 4 — Backend Go: Gọi GPTi2 Store API (Async Jobs):**
Do Infographic thường yêu cầu kích thước lớn và chất lượng cao (ví dụ `size: "3:4"`, `quality: "high"`), thời gian xử lý có thể vượt quá 100 giây (dẫn đến Cloudflare trả lỗi `524 Timeout`). Vì vậy, Go **bắt buộc** phải dùng luồng bất đồng bộ (Async Jobs).

```go
// Giả mã Golang — Gọi GPTi2 Store sinh ảnh bất đồng bộ
func (s *GPTi2Service) CreateInfographic(ctx context.Context, prompt string) (string, error) {
    // 1. Tạo Idempotency Key để chống trừ tiền trùng nếu retry
    idempotencyKey := uuid.New().String()

    // 2. Chuẩn bị payload JSON
    payload := map[string]interface{}{
        "model":      "gpt-image-2",
        "prompt":     prompt,
        "size":       "3:4",           // GPTi2 tự quy về 768x1024
        "quality":    "medium",        // Cân bằng giữa chất lượng và tốc độ
        "background": "opaque",
        "n":          1,
    }

    // 3. Gọi endpoint Async Jobs (KHÔNG phải /generations thông thường)
    req, _ := http.NewRequest("POST", "https://gpti2.store/v1/images/jobs", toJSON(payload))
    req.Header.Set("Authorization", "Bearer " + s.apiKey)
    req.Header.Set("Content-Type", "application/json")
    req.Header.Set("Idempotency-Key", idempotencyKey)
    req.Header.Set("Prefer", "respond-async")      // Luôn gửi header này

    resp, err := s.httpClient.Do(req)
    // HTTP 202 Accepted — GPTi2 trả về job_id ngay, KHÔNG chờ ảnh xong
    // Body: {"id": "job_abc123", "status": "queued", "price_vnd": 250}

    return jobID, nil
}
```

**Bước 5 — Backend Go: Goroutine Polling (Hỏi thăm tiến độ):**
Sau khi nhận được `job_id`, Go tạo một Goroutine chạy ngầm. Goroutine này lặp mỗi 5 giây để gọi `GET /v1/images/jobs/{job_id}` kiểm tra trạng thái:

```go
// Giả mã Golang — Goroutine Polling + WebSocket Broadcasting
func (s *GPTi2Service) PollJobAndBroadcast(jobID string, wsConn *websocket.Conn) {
    ticker := time.NewTicker(5 * time.Second)
    defer ticker.Stop()

    for range ticker.C {
        // Gọi GPTi2 hỏi tiến độ
        status, data, _ := s.CheckJobStatus(jobID)
        // status lần lượt chuyển: "queued" -> "running" -> "succeeded"/"failed"

        // Gửi trạng thái về React qua WebSocket
        wsConn.WriteJSON(map[string]interface{}{
            "type":   "job_progress",
            "status": status,
        })

        if status == "succeeded" {
            // data[0].url chứa URL ảnh kết quả (link tồn tại 1 giờ)
            imageURL := data[0].URL

            // QUAN TRỌNG: Tải ảnh về server nội bộ NGAY vì GPTi2 xóa sau 1 giờ
            localPath, _ := s.DownloadAndSave(imageURL)

            // Lưu record vào DB
            db.CreateImageAsset(workspaceID, localPath, imageURL)

            // Gửi URL nội bộ cho React hiển thị
            wsConn.WriteJSON(map[string]interface{}{
                "type":      "generation_complete",
                "image_url": "/static/images/" + localPath,
            })
            return // Kết thúc Goroutine
        }

        if status == "failed" {
            // GPTi2 tự hoàn tiền khi job failed
            wsConn.WriteJSON(map[string]interface{}{
                "type":  "generation_failed",
                "error": "Hệ thống AI gặp lỗi. Vui lòng thử lại.",
            })
            return
        }
    }
}
```

**Bước 6 — React: Nhận ảnh qua WebSocket và hiển thị lên Canvas:**
React lắng nghe sự kiện `generation_complete` từ WebSocket. Khi nhận được, nó tải ảnh từ URL nội bộ của Server và đặt vào Canvas làm Layer nền (BackgroundLayer):

```tsx
// Giả mã React — Nhận ảnh và đặt vào Canvas
ws.onmessage = (event) => {
  const msg = JSON.parse(event.data);

  if (msg.type === 'job_progress') {
    setLoadingStatus(msg.status);  // Hiển thị: "Đang xếp hàng..." / "Đang vẽ..."
  }

  if (msg.type === 'generation_complete') {
    // Tải ảnh vào Fabric.js làm Background Layer
    fabric.Image.fromURL(msg.image_url, (img) => {
      img.set({
        left: 0, top: 0,
        scaleX: canvas.width! / img.width!,    // Co dãn vừa khít Canvas
        scaleY: canvas.height! / img.height!,
        selectable: false,   // Layer nền KHÔNG cho phép kéo thả
        evented: false,      // Không phản hồi sự kiện chuột
      });
      canvas.insertAt(img, 0);  // Chèn ở z-index = 0 (dưới cùng)
      canvas.renderAll();
    });
    setLoadingStatus(null);  // Tắt loading
  }
};
```

---

### 4.3. Chức năng 2: Chỉnh sửa cục bộ — Thay thế chi tiết bằng Khoanh vùng (Bounding Box + GPTi2 Edits)

Đây là chức năng cốt lõi, thể hiện giá trị USP của đồ án: người dùng chỉ vào một vật thể trên Infographic và yêu cầu AI thay đổi chính xác vật thể đó mà không làm ảnh hưởng phần còn lại.

#### Quy trình từng bước:

**Bước 1 — Người dùng chọn chế độ "Khoanh vùng" trên Toolbar:**
React chuyển Canvas sang chế độ Selection. Khi người dùng nhấn giữ chuột và kéo, một hình chữ nhật đỏ viền đứt (dashed red rectangle) hiện lên trực quan trên Canvas:

```tsx
// Giả mã React — Vẽ Bounding Box trên Canvas
let selectionRect: fabric.Rect | null = null;
let startX = 0, startY = 0;

canvas.on('mouse:down', (opt) => {
  if (currentTool !== 'crop') return;
  const pointer = canvas.getPointer(opt.e);
  startX = pointer.x;
  startY = pointer.y;

  selectionRect = new fabric.Rect({
    left: startX, top: startY, width: 0, height: 0,
    fill: 'rgba(255, 0, 0, 0.15)',          // Đỏ bán trong suốt
    stroke: 'red', strokeWidth: 2,
    strokeDashArray: [5, 5],                // Đường viền đứt nét
    selectable: false,
  });
  canvas.add(selectionRect);
});

canvas.on('mouse:move', (opt) => {
  if (!selectionRect) return;
  const pointer = canvas.getPointer(opt.e);
  selectionRect.set({
    width: Math.abs(pointer.x - startX),
    height: Math.abs(pointer.y - startY),
    left: Math.min(pointer.x, startX),
    top: Math.min(pointer.y, startY),
  });
  canvas.renderAll();
});

canvas.on('mouse:up', () => {
  if (!selectionRect) return;
  // Lưu tọa độ vùng chọn vào State
  setCropRegion({
    x: selectionRect.left!, y: selectionRect.top!,
    w: selectionRect.width!, h: selectionRect.height!,
  });
  // Giữ hình chữ nhật trên Canvas cho người dùng thấy vùng đã chọn
});
```

**Bước 2 — Người dùng gõ yêu cầu chỉnh sửa vào Chat:**
Sau khi khoanh vùng xong, người dùng gõ vào Chat: *"Đổi biểu đồ hình tròn này thành biểu đồ hình cột"*.

**Bước 3 — React: Trích xuất (Crop) vùng đã chọn thành ảnh riêng:**
React sử dụng hàm `toDataURL` có tham số `multiplier` và crop để cắt đúng vùng đã khoanh ra thành một bức ảnh nhỏ. Bức ảnh nhỏ này chính là `@2` trong cú pháp tham chiếu của GPTi2:

```tsx
// Giả mã React — Crop vùng đã chọn thành ảnh Base64
function extractCroppedImage(
  canvas: fabric.Canvas, 
  region: {x: number, y: number, w: number, h: number}
): string {
  // Tạm ẩn hình chữ nhật Bounding Box khỏi Canvas
  canvas.remove(selectionRect);

  // Xuất toàn bộ Canvas ra DataURL rồi crop theo tọa độ
  const fullDataURL = canvas.toDataURL({
    format: 'png',
    left: region.x,
    top: region.y,
    width: region.w,
    height: region.h,
    multiplier: 1,    // Giữ nguyên tỷ lệ pixel
  });

  return fullDataURL;  // "data:image/png;base64,iVBOR..."
}
```

**Bước 4 — React: Gửi Payload gồm 3 thành phần xuống Backend:**
```tsx
// Giả mã React — Gửi FormData lên Backend Go
async function submitEditRequest() {
  const formData = new FormData();
  
  // Ảnh gốc toàn cảnh (@1) — lấy toàn bộ Canvas
  const originalBlob = await canvasToBlob(canvas);
  formData.append('original_image', originalBlob, 'original.png');
  
  // Ảnh vùng crop (@2) — chỉ vùng đã khoanh
  const croppedDataURL = extractCroppedImage(canvas, cropRegion);
  const croppedBlob = dataURLToBlob(croppedDataURL);
  formData.append('cropped_image', croppedBlob, 'crop.png');
  
  // Thông tin bổ sung
  formData.append('workspace_id', workspaceId);
  formData.append('instruction', 'Đổi biểu đồ hình tròn này thành biểu đồ hình cột');
  formData.append('crop_region', JSON.stringify(cropRegion));  // Tọa độ (x,y,w,h)

  const res = await fetch('/api/v1/workspace/' + workspaceId + '/edit', {
    method: 'POST', body: formData,
  });
  const { task_id } = await res.json();
  // Chuyển sang lắng nghe WebSocket với task_id này
}
```

**Bước 5 — Backend Go: Nhận Payload, xây dựng Prompt và gọi GPTi2 Edits:**
Go nhận 2 file ảnh + câu lệnh text. Nó sẽ xây dựng prompt sử dụng **cú pháp tham chiếu `@1` `@2`** đặc biệt của GPTi2, trong đó `@1` trỏ đến ảnh gốc và `@2` trỏ đến ảnh vùng cần sửa:

```go
// Giả mã Golang — Nhận request chỉnh sửa và gọi GPTi2 Edits
func (h *EditHandler) HandleEditRequest(c *gin.Context) {
    // 1. Parse multipart form
    originalFile, _ := c.FormFile("original_image")    // Ảnh toàn cảnh (@1)
    croppedFile, _ := c.FormFile("cropped_image")      // Ảnh vùng crop (@2)
    instruction := c.PostForm("instruction")           // "Đổi biểu đồ tròn thành cột"
    cropRegionJSON := c.PostForm("crop_region")        // Tọa độ {x,y,w,h}

    // 2. Xây dựng Prompt kỹ thuật sử dụng cú pháp tham chiếu @1 @2 của GPTi2
    //    @1 = ảnh đầu tiên trong image[], @2 = ảnh thứ hai trong image[]
    engineeredPrompt := fmt.Sprintf(
        "Trong ảnh @1, tìm phần tử giống hệt @2 rồi %s. "+
        "Giữ nguyên hoàn toàn phần còn lại của ảnh @1, "+
        "không thay đổi bố cục, màu nền, và các phần tử khác. "+
        "Phong cách đồ họa phẳng, chuyên nghiệp.",
        instruction,
    )
    // Kết quả: "Trong ảnh @1, tìm phần tử giống hệt @2 rồi Đổi biểu đồ
    //           hình tròn này thành biểu đồ hình cột. Giữ nguyên hoàn toàn..."

    // 3. Tạo multipart request gửi GPTi2 endpoint Edits (dạng Jobs vì ảnh lớn)
    body := &bytes.Buffer{}
    writer := multipart.NewWriter(body)

    // Gắn ảnh gốc làm image[] thứ 1 (tương ứng @1)
    part1, _ := writer.CreateFormFile("image[]", "original.png")
    io.Copy(part1, originalFile.Open())

    // Gắn ảnh crop làm image[] thứ 2 (tương ứng @2)
    part2, _ := writer.CreateFormFile("image[]", "crop.png")
    io.Copy(part2, croppedFile.Open())

    // Gắn prompt và các tham số
    writer.WriteField("prompt", engineeredPrompt)
    writer.WriteField("size", "3:4")             // Giữ nguyên tỷ lệ gốc
    writer.WriteField("quality", "medium")
    writer.Close()

    // 4. Gọi API GPTi2 — endpoint chỉnh sửa dạng Jobs (bất đồng bộ)
    req, _ := http.NewRequest("POST",
        "https://gpti2.store/v1/images/jobs/edits", body)
    req.Header.Set("Authorization", "Bearer " + apiKey)
    req.Header.Set("Content-Type", writer.FormDataContentType())
    req.Header.Set("Idempotency-Key", uuid.New().String())

    resp, _ := httpClient.Do(req)
    // HTTP 202 → {"id": "job_xyz", "status": "queued"}

    // 5. Trả task_id cho React, khởi chạy Goroutine polling (giống mục 4.2)
    c.JSON(200, gin.H{"task_id": jobID})
    go pollJobAndBroadcast(jobID, wsConn, workspaceID, cropRegionJSON)
}
```

**Bước 6 — React: Nhận ảnh đã chỉnh sửa và ghép lại vào Canvas:**
Khi Goroutine polling nhận được kết quả `succeeded` từ GPTi2, ảnh mới (đã sửa) được gửi về React qua WebSocket. React sẽ thay thế ảnh Background Layer cũ bằng ảnh mới:

```tsx
// Giả mã React — Thay ảnh nền bằng ảnh đã chỉnh sửa
ws.onmessage = (event) => {
  const msg = JSON.parse(event.data);
  if (msg.type === 'edit_complete') {
    // Xóa Background Layer cũ
    const oldBg = canvas.item(0);
    canvas.remove(oldBg);
    // Nạp ảnh mới làm Background
    fabric.Image.fromURL(msg.image_url, (newImg) => {
      newImg.set({
        left: 0, top: 0,
        scaleX: canvas.width! / newImg.width!,
        scaleY: canvas.height! / newImg.height!,
        selectable: false, evented: false,
      });
      canvas.insertAt(newImg, 0);   // z-index = 0
      canvas.renderAll();
    });
    // Xóa hình chữ nhật Bounding Box (nếu còn)
    canvas.remove(selectionRect);
    // Lưu snapshot vào edit_history cho Undo
    saveToHistory(canvas);
  }
};
```

---

### 4.4. Chức năng 3: Thêm Sticker/Icon bằng Ảnh nền trong suốt (Transparent Layer)

#### Quy trình từng bước:

**Bước 1 — Người dùng chat: *"Thêm icon chiếc cúp vàng"*.**
Backend Go nhận diện ý định (intent) là "thêm vật thể mới" (chứ không phải sửa vật thể cũ).

**Bước 2 — Backend Go: Gọi GPTi2 với `background: "transparent"`:**
```go
// Giả mã Golang — Sinh icon nền trong suốt
payload := map[string]interface{}{
    "model":      "gpt-image-2",
    "prompt":     "một chiếc cúp vàng sáng bóng, phong cách flat vector icon, " +
                  "không có nền, không có bóng đổ, không có chữ",
    "size":       "1:1",             // Icon thường là hình vuông
    "quality":    "medium",
    "background": "transparent",     // Tham số then chốt: nền trong suốt
    "n":          1,
}
// Lưu ý quan trọng từ docs GPTi2:
// - KHÔNG tả nền trong prompt khi dùng transparent (mâu thuẫn)
// - Ảnh trả về là PNG có kênh alpha thật
// - Không phụ thu thêm phí cho transparent
```

**Bước 3 — React: Nhận PNG trong suốt, tạo Layer mới trên Canvas:**
```tsx
// Giả mã React — Thêm sticker vào Canvas như một Layer độc lập
ws.onmessage = (event) => {
  const msg = JSON.parse(event.data);
  if (msg.type === 'sticker_ready') {
    fabric.Image.fromURL(msg.image_url, (stickerImg) => {
      stickerImg.set({
        left: canvas.width! / 2 - 75,  // Đặt giữa Canvas
        top: canvas.height! / 2 - 75,
        scaleX: 0.3, scaleY: 0.3,      // Thu nhỏ để vừa mắt
        selectable: true,    // CHO PHÉP người dùng nhấp để chọn
        hasControls: true,   // Hiện các nút kéo góc, xoay
        hasBorders: true,    // Hiện viền khi được chọn
        cornerStyle: 'circle',
        transparentCorners: false,
      });
      // Thêm metadata để hệ thống biết đây là Sticker Layer
      stickerImg.data = { layerType: 'sticker', assetId: msg.asset_id };

      canvas.add(stickerImg);   // Tự động xếp lên trên Background
      canvas.setActiveObject(stickerImg);  // Focus vào sticker mới
      canvas.renderAll();
    });
  }
};
```

Người dùng giờ có thể: nhấp chuột vào chiếc cúp → kéo thả sang vị trí mong muốn → kéo góc để phóng to/thu nhỏ → kéo nút tròn phía trên để xoay.

---

### 4.5. Chức năng 4: Vẽ tự do + Chỉnh sửa vùng bất kỳ (Free Drawing Brush Mode)

Ngoài Bounding Box (hình chữ nhật), hệ thống cho phép người dùng dùng cọ tô vẽ tự do lên các vùng có hình dạng phức tạp (ví dụ: tô theo đường viền một con cá, một đám mây bất đối xứng).

#### Quy trình:

**Bước 1 — React: Kích hoạt chế độ cọ vẽ:**
```tsx
// Giả mã React — Bật Free Drawing Mode trên Fabric.js
function enableBrushMode() {
  canvas.isDrawingMode = true;
  canvas.freeDrawingBrush = new fabric.PencilBrush(canvas);
  canvas.freeDrawingBrush.color = 'rgba(255, 0, 0, 0.4)';  // Đỏ bán trong suốt
  canvas.freeDrawingBrush.width = 30;                       // Bề ngang nét cọ (pixel)
}
```

**Bước 2 — Tạo ảnh "Highlight" để GPTi2 hiểu vùng cần sửa:**
Khi người dùng tô xong và bấm "Xác nhận", React xuất ra một bức ảnh trong đó phần người dùng tô nổi bật trên nền ảnh gốc. Bức ảnh này sẽ đóng vai trò `@2` để GPTi2 biết cần sửa chỗ nào:

```tsx
// Giả mã React — Xuất ảnh vùng tô highlight
function exportHighlightedArea(): { regionImage: Blob; originalImage: Blob } {
  // 1. Lấy bounding box của tất cả nét vẽ
  const brushStrokes = canvas.getObjects('path');
  const group = new fabric.Group(brushStrokes);
  const bounds = group.getBoundingRect();   // {left, top, width, height}

  // 2. Crop vùng tô (bao gồm cả nét cọ đỏ) để GPTi2 nhìn thấy vùng cần sửa
  const regionDataURL = canvas.toDataURL({
    format: 'png',
    left: bounds.left, top: bounds.top,
    width: bounds.width, height: bounds.height,
  });

  // 3. Xuất toàn bộ ảnh gốc (ẩn nét cọ đi)
  brushStrokes.forEach(s => s.set({ visible: false }));
  canvas.renderAll();
  const originalDataURL = canvas.toDataURL({ format: 'png' });
  brushStrokes.forEach(s => s.set({ visible: true }));

  return {
    regionImage: dataURLToBlob(regionDataURL),
    originalImage: dataURLToBlob(originalDataURL),
  };
}
```

**Bước 3 — Backend Go: Gọi GPTi2 Edits tương tự Bounding Box:**
Luồng xử lý giống hệt mục 4.3 ở trên: gửi `image[0]` = ảnh gốc (`@1`), `image[1]` = ảnh vùng tô (`@2`), kèm prompt kỹ thuật: *"Trong ảnh @1, tìm vùng giống @2 rồi [yêu cầu của người dùng]..."*

---

### 4.6. Chức năng 5: Xuất bản thiết kế cuối cùng (Flatten & Export)

Khi người dùng đã hoàn tất mọi chỉnh sửa (ảnh nền + nhiều sticker + nhiều text box), cần xuất ra một file ảnh phẳng duy nhất.

```tsx
// Giả mã React — Flatten tất cả Layer và xuất file
function exportFinalImage(format: 'png' | 'jpeg') {
  // Tạm bỏ tất cả các viền chọn (control handles) trước khi xuất
  canvas.discardActiveObject();
  canvas.getObjects().forEach(obj => {
    obj.set({ hasControls: false, hasBorders: false });
  });
  canvas.renderAll();

  // Xuất toàn bộ Canvas thành một ảnh phẳng duy nhất
  const dataURL = canvas.toDataURL({
    format: format,
    quality: 1.0,          // Chất lượng tối đa
    multiplier: 2,         // Xuất gấp đôi độ phân giải (Retina)
  });

  // Trigger download
  const link = document.createElement('a');
  link.download = `infographic_${Date.now()}.${format}`;
  link.href = dataURL;
  link.click();

  // Khôi phục control handles
  canvas.getObjects().forEach(obj => {
    if (obj.data?.layerType === 'sticker') {
      obj.set({ hasControls: true, hasBorders: true });
    }
  });
}
```

---

### 4.7. Cơ chế Bảo vệ và Xử lý Lỗi từ GPTi2 Store (Error Handling)

Backend Go phải bắt và xử lý tất cả các mã lỗi có thể xảy ra:

| Mã HTTP | Lỗi GPTi2 | Xử lý trong Go | Hiển thị trên React |
|---|---|---|---|
| `400` | `invalid_size` / `invalid_quality` | Log warning, fallback sang kích thước mặc định `1024x1024` | Không thông báo, tự sửa |
| `400` | `image_truncated` / `invalid_image` | Đọc `image_index`, log ảnh nào bị lỗi | "Ảnh tải lên bị hỏng, vui lòng thử lại" |
| `401` | `invalid_api_key` | Dừng hệ thống, alert admin | "Hệ thống bảo trì, vui lòng quay lại sau" |
| `402` | `insufficient_balance` | Đọc `price_breakdown` để biết thiếu bao nhiêu | "Đã hết lượt tạo ảnh miễn phí" |
| `429` | `rate_limit_exceeded` | Đọc header `Retry-After`, đặt timer retry | "Hệ thống đang bận, thử lại sau X giây" (hiển thị đếm ngược) |
| `503` | `server_draining` | Tự động retry sau 15 giây | "Đang kết nối lại..." |

---

## PHẦN 5: LỰA CHỌN CÔNG NGHỆ VÀ CÔNG CỤ (TECH STACK)
- **Frontend:** ReactJS, TypeScript, Fabric.js (Canvas API), Zustand (Quản lý trạng thái), TailwindCSS.
- **Backend:** Golang (Gin Framework), Gorilla WebSocket (Real-time).
- **Hạ tầng & Third-party:** GPTi2 store API (Base URL: `https://gpti2.store/v1`), PostgreSQL, Local File Storage (lưu ảnh vĩnh viễn vì GPTi2 xóa ảnh sau 1 giờ).

---

## PHẦN 6: LỘ TRÌNH THỰC HIỆN ĐỒ ÁN (15 TUẦN)
* **Giai đoạn 1 (Tuần 1-3):** Nghiên cứu lý thuyết Prompt Engineering. Đọc tài liệu GPTi2 Store API. Thiết kế Database Schema, API Contract, UI Mockup.
* **Giai đoạn 2 (Tuần 4-8):** Xây dựng Backend Go: module gọi GPTi2 Async Jobs, Goroutine polling, WebSocket broadcasting. Xây dựng React: giao diện Chat, Canvas cơ bản, luồng Text-to-Infographic.
* **Giai đoạn 3 (Tuần 9-12):** Tích hợp Fabric.js: Bounding Box, Brush Mode, Layer Management. Xây dựng luồng chỉnh sửa cục bộ (Edits + cú pháp `@1` `@2`). Tính năng sinh Sticker nền trong suốt.
* **Giai đoạn 4 (Tuần 13-15):** Xây dựng Error Handling đầy đủ (402, 429, 503). Viết Unit Test. Hoàn thiện quyển Báo cáo Đồ án Tốt nghiệp.
