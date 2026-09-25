# InfoCraft VI — Kế hoạch Demo (Màn hình chính, không cần Auth/DB)

> **Phạm vi:** Chỉ xây 1 màn hình chính (single-page demo). Không đăng nhập, không database thật, dữ liệu mock/in-memory. Mục tiêu: thuyết phục được **luồng đầu cuối** từ nhập dữ liệu → AI gợi ý → preview infographic → xuất file.

---

## Kiến trúc Demo

```
┌─────────────────────────────────────────────────────────┐
│  Next.js Frontend (port 3000)                            │
│  Single page: /  (app/page.tsx hoặc app/demo/page.tsx)  │
│                                                          │
│  ┌──────────┐  ┌──────────┐  ┌──────────┐  ┌────────┐  │
│  │ Step 1   │  │ Step 2   │  │ Step 3   │  │Step 4  │  │
│  │ Nhập DL  │→ │ AI Đề XL │→ │ Preview  │→ │ Xuất   │  │
│  └──────────┘  └──────────┘  └──────────┘  └────────┘  │
└────────────────────────┬────────────────────────────────┘
                         │ HTTP (fetch)
┌────────────────────────▼────────────────────────────────┐
│  Go Backend (port 18080)                                 │
│  /api/v1/analyze      → mock LLM analysis               │
│  /api/v1/suggest      → gợi ý template/format           │
│  /api/v1/render       → render SVG infographic           │
│  /api/v1/export       → xuất PNG/PDF                    │
│  /api/v1/images/generate → mock image generation         │
└─────────────────────────────────────────────────────────┘
```

---

## Phân chia công việc

### TV1 — Frontend (Next.js + React)
### TV2 — Backend (Go + chi)

> Cả 2 làm **full-stack từ đầu đến cuối** cho feature mình phụ trách.  
> Contract API được chốt trong **Bảng Interface** bên dưới — ai xong trước thì mock phần còn lại.

---

## TV1 — Frontend: Luồng 4 bước

### Màn hình tổng thể

```
┌──────────────────────────────────────────────────────────┐
│  [Logo] InfoCraft                    [Xuất PNG] [Xuất PDF]│
├──────────────────────────────────────────────────────────┤
│  ① Nhập DL  ─→  ② AI Phân Tích  ─→  ③ Preview  ─→  ④ Xuất│  ← stepper
├─────────────────────────┬────────────────────────────────┤
│  Panel trái (40%)       │  Panel phải (60%)              │
│  Form / Controls        │  Canvas Preview                │
└─────────────────────────┴────────────────────────────────┘
```

### TV1-1: Layout Shell + Stepper

**File:** `src/app/page.tsx` (hoặc `src/app/demo/page.tsx`)  
**Việc làm:**
- Header: logo + nút xuất
- Stepper horizontal 4 bước (Nhập → Phân tích → Preview → Xuất)
- 2-panel layout (split pane: bên trái form, bên phải preview)
- State máy: `step: 1|2|3|4`, `inputData`, `analysisResult`, `selectedTemplate`
- Dùng Zustand hoặc `useState` đơn giản (không cần Zustand cho demo)

**Done khi:** shell render, stepper chuyển bước bấm được.

---

### TV1-2: Step 1 — Nhập dữ liệu đa dạng

**File:** `src/features/generation/components/InputPanel.tsx`

**4 tab input:**

| Tab | Mô tả | Input |
|-----|-------|-------|
| 📝 Text | Nhập thủ công | `<textarea>` |
| 📊 CSV/Excel | Upload file | `<input type="file" accept=".csv,.xlsx">` |
| 🔗 Link bài báo | URL crawl (mock) | `<input type="url">` |
| 📈 Bảng số liệu | Nhập nhanh dạng bảng | Mini table editor |

**Việc làm FE:**
- 4-tab component, state `{ type, rawContent }`
- CSV parser: `papaparse` để preview bảng trước khi submit
- Table editor: `<table>` editable cells (contentEditable)
- Gọi `POST /api/v1/analyze` khi nhấn "Phân tích →"

**Done khi:** 4 tab hoạt động, gọi API được (với mock response hardcode nếu BE chưa xong).

---

### TV1-3: Step 2 — AI Đề xuất

**File:** `src/features/generation/components/SuggestionPanel.tsx`

AI trả về:
```ts
type AnalysisResult = {
  suggestedType: "timeline" | "comparison" | "process" | "statistics" | "hierarchy";
  confidence: number; // 0–1
  reasoning: string;
  suggestedTemplates: Template[];
  brandKitOptions: BrandKitPreset[];
};
```

**Việc làm FE:**
- Card "AI đề xuất": hiển thị loại infographic + lý do (animated typing effect)
- Grid template thumbnails (6–8 ảnh SVG placeholder), có highlight template được chọn
- **Brand Kit panel:**
  - Upload logo (preview)
  - Color palette picker (3 màu chủ đạo)
  - Font selector (Noto Sans, Roboto, Playfair, Inter)
- **Industry template filter:** dropdown chọn ngành (Giáo dục, Marketing, Tài chính, Y tế, Công nghệ)
- Nút "Preview →" → step 3

**Done khi:** chọn template + brand kit → dữ liệu được ghi vào state.

---

### TV1-4: Step 3 — Preview Canvas

**File:** `src/features/generation/components/PreviewCanvas.tsx`

**Việc làm FE:**
- Gọi `POST /api/v1/render` với `{ type, data, template, brandKit }`
- Hiển thị SVG response trực tiếp trong `<div dangerouslySetInnerHTML>` hoặc `<object>`
- Loading skeleton khi đang render
- **Prompt-to-image box:** `<textarea>` nhập prompt → gọi `POST /api/v1/images/generate` → hiển thị ảnh placeholder trả về
- Zoom in/out (CSS transform scale)
- Toggle dark/light preview background

**Done khi:** SVG preview hiển thị, prompt box hoạt động với mock image.

---

### TV1-5: Step 4 — Xuất

**File:** `src/features/generation/components/ExportPanel.tsx`

**Việc làm FE:**
- Nút **Xuất PNG**: gọi `GET /api/v1/export?format=png` → download blob
- Nút **Xuất SVG**: `GET /api/v1/export?format=svg`
- Nút **Xuất PDF**: `GET /api/v1/export?format=pdf`
- (Optional) Nút "Tải file chỉnh sửa (.json)": download DocumentSpec JSON hiện tại
- Hiển thị thông báo "Đang xuất..." → "Tải xuống thành công ✓"

**Done khi:** 3 format download được (có thể dùng `svgToPng` client-side hoặc nhờ BE).

---

### TV1 File Structure

```
frontend/src/
  app/
    page.tsx                    ← Demo shell + stepper
    globals.css                 ← Design tokens
  features/
    generation/
      components/
        InputPanel.tsx          ← TV1-2
        SuggestionPanel.tsx     ← TV1-3
        PreviewCanvas.tsx       ← TV1-4
        ExportPanel.tsx         ← TV1-5
        TemplateGrid.tsx        ← grid chọn template
        BrandKitPanel.tsx       ← logo/color/font
      hooks/
        useAnalysis.ts          ← TanStack Query POST /analyze
        useRender.ts            ← TanStack Query POST /render
        useImageGen.ts          ← TanStack Query POST /images/generate
      types/
        index.ts                ← shared types
  lib/
    api/
      client.ts                 ← fetch wrapper
      analyze.ts
      render.ts
      export.ts
```

---

## TV2 — Backend: API Mock + Logic

### TV2-1: Endpoint `/api/v1/analyze`

**File:** `internal/generation/handler.go`  
**Method:** `POST /api/v1/analyze`

**Request:**
```json
{
  "inputType": "text|csv|url|table",
  "content": "...",
  "url": "https://..."
}
```

**Logic (mock, không cần LLM thật):**
- Đếm từ khóa trong `content`: nếu có "bước", "quy trình" → `process`; "so sánh", "vs" → `comparison`; số liệu nhiều → `statistics`; ngày tháng → `timeline`
- Trả `suggestedType` + `confidence` (rule-based đơn giản)
- Trả list 6 template hardcode theo type

**Response:**
```json
{
  "suggestedType": "process",
  "confidence": 0.87,
  "reasoning": "Nội dung mô tả các bước tuần tự, phù hợp với dạng quy trình.",
  "suggestedTemplates": [...],
  "processingTime": 120
}
```

**Done khi:** POST với text bất kỳ → trả JSON hợp lệ.

---

### TV2-2: Endpoint `/api/v1/render`

**File:** `internal/generation/render.go`  
**Method:** `POST /api/v1/render`

**Request:**
```json
{
  "type": "process",
  "templateId": "template-process-01",
  "data": { "title": "...", "steps": [...] },
  "brandKit": {
    "primaryColor": "#126B5E",
    "fontFamily": "Noto Sans",
    "logoUrl": null
  },
  "canvas": { "width": 1080, "height": 1440 }
}
```

**Logic:** Sinh SVG từ template Go (dùng `text/template` hoặc hard-code SVG strings).  
Có ít nhất **5 SVG template** cho 5 loại infographic:

| Template ID | Loại | Mô tả |
|------------|------|-------|
| `process-01` | Quy trình | Các bước dọc với số thứ tự và icon |
| `comparison-01` | So sánh | 2 cột so sánh A vs B |
| `statistics-01` | Thống kê | Bar chart + số liệu nổi bật |
| `timeline-01` | Timeline | Trục thời gian ngang |
| `hierarchy-01` | Phân cấp | Cây tổ chức |

Mỗi template nhận `brandKit.primaryColor` và inject vào SVG fill/stroke.

**Response:** `Content-Type: image/svg+xml`, body là SVG string.

**Done khi:** POST → nhận SVG có màu đúng với brandKit.

---

### TV2-3: Endpoint `/api/v1/export`

**File:** `internal/generation/export.go`  
**Method:** `GET /api/v1/export?format=png|svg|pdf&docId=...`

**Logic:**
- `svg`: trả lại SVG đã cache (session in-memory hoặc query param `svgData`)
- `png`: dùng thư viện `github.com/srwiley/oksvg` + `rasterx` để rasterize SVG → PNG bytes
- `pdf`: wrap SVG trong PDF đơn giản (dùng `github.com/jung-kurt/gofpdf` hoặc chỉ embed SVG trong HTML → dùng chromedp headless nếu cần)
- Header: `Content-Disposition: attachment; filename="infographic.png"`

> **Fallback đơn giản:** nếu convert phức tạp, trả file SVG rename thành `.png` — demo vẫn download được.

**Done khi:** 3 format download được file.

---

### TV2-4: Endpoint `/api/v1/images/generate`

**File:** `internal/images/handler.go` (đã có structure từ guide)  
**Method:** `POST /api/v1/images/generate`

**Request:**
```json
{ "prompt": "A modern tech illustration of AI", "style": "flat" }
```

**Logic:** Dùng `MockAdapter` đã định nghĩa trong guide → trả `placeholder.png` từ `testdata/`.

**Response:**
```json
{
  "jobId": "mock-abc-123",
  "status": "done",
  "imageUrl": "/api/v1/assets/mock-asset-001"
}
```

Thêm `GET /api/v1/assets/:id` serve file PNG từ `testdata/`.

**Done khi:** FE gửi prompt → nhận URL ảnh placeholder → hiển thị được.

---

### TV2-5: Endpoint `/api/v1/suggest/templates`

**File:** `internal/generation/handler.go`  
**Method:** `GET /api/v1/suggest/templates?industry=education&type=process`

Trả danh sách template theo `industry` + `type`. Dữ liệu hardcode trong Go slice.

**Response:**
```json
{
  "templates": [
    { "id": "edu-process-01", "name": "Quy trình học tập", "industry": "education", "type": "process", "thumbnailUrl": "/static/thumbnails/edu-process-01.svg" }
  ]
}
```

---

### TV2 File Structure

```
backend/
  internal/
    generation/
      handler.go      ← route handler /analyze, /suggest
      render.go       ← SVG template engine
      export.go       ← PNG/PDF export
      templates/
        process.svg.tmpl
        comparison.svg.tmpl
        statistics.svg.tmpl
        timeline.svg.tmpl
        hierarchy.svg.tmpl
      types.go        ← shared request/response structs
    images/
      handler.go      ← /images/generate + /assets/:id
      adapter.go      ← interface (đã có)
      mock/
        adapter.go    ← MockAdapter (đã có)
  platform/
    httpserver/
      router.go       ← mount tất cả routes
```

---

## Bảng Interface chốt (TV1 ↔ TV2)

| Endpoint | Method | Ai làm BE | Ai dùng FE | Status mock |
|----------|--------|-----------|------------|-------------|
| `/api/v1/analyze` | POST | TV2 | TV1-Step2 | TV1 hardcode response khi chờ |
| `/api/v1/render` | POST | TV2 | TV1-Step3 | TV1 dùng SVG file tĩnh khi chờ |
| `/api/v1/export` | GET | TV2 | TV1-Step4 | TV1 trigger download blob |
| `/api/v1/suggest/templates` | GET | TV2 | TV1-Step2 | TV1 hardcode 6 templates |
| `/api/v1/images/generate` | POST | TV2 | TV1-Step3 | TV1 show placeholder img |
| `/api/v1/assets/:id` | GET | TV2 | TV1-Step3 | TV1 dùng `testdata/placeholder.png` |
| `/api/v1/health` | GET | TV2 | TV1-Header | Đã có |

**Rule:** Ai làm FE trước thì mock data theo đúng shape type. Khi BE xong chỉ thay URL → không đổi component.

---

## Thứ tự làm (Timeline ~ 3–5 ngày)

### Ngày 1: Chạy song song
| TV1 | TV2 |
|-----|-----|
| Layout shell + stepper + dummy state | Router mount + `/health` + `/analyze` mock rule-based |
| InputPanel: tab text + URL | SVG template `process-01` đơn giản |

### Ngày 2
| TV1 | TV2 |
|-----|-----|
| InputPanel hoàn chỉnh (CSV, table) | Hoàn thiện 5 SVG templates + `/render` |
| SuggestionPanel với hardcode mock | TemplateData structs + inject brandKit color |

### Ngày 3
| TV1 | TV2 |
|-----|-----|
| PreviewCanvas: gọi `/render` thật | Export PNG (oksvg) + PDF (basic) |
| BrandKit panel (color picker, font, logo) | `/images/generate` + `/assets/:id` |

### Ngày 4: Tích hợp và polish
| TV1 & TV2 |
|-----------|
| Wire tất cả API thật (bỏ mock) |
| ExportPanel: download 3 format |
| Test end-to-end flow |
| UI polish: animation, loading states |

### Ngày 5: Demo rehearsal
- Chạy full flow: nhập text → AI gợi ý → chọn template → brand kit → preview → prompt image → xuất PNG
- Fix bug, cải thiện UX

---

## Tiêu chí Demo Done ✓

- [ ] **Input:** 4 loại nhập liệu hoạt động (text, CSV, URL, table)
- [ ] **AI Analysis:** POST `/analyze` trả `suggestedType` + `reasoning`
- [ ] **Suggestions:** Grid 6 template hiển thị, highlight khi chọn
- [ ] **Industry filter:** dropdown lọc template theo ngành
- [ ] **Brand Kit:** màu, font, logo preview hoạt động
- [ ] **Preview:** SVG infographic render đúng màu brandKit
- [ ] **Prompt Image:** nhập prompt → ảnh placeholder hiển thị trong preview
- [ ] **Export PNG:** download file `.png`
- [ ] **Export SVG:** download file `.svg`
- [ ] **Export PDF:** download file `.pdf`
- [ ] **CORS:** FE :3000 → BE :18080 không lỗi
- [ ] **Responsive:** không vỡ layout trên màn 1366×768

---

## Ghi chú kỹ thuật

### Frontend dependencies cần thêm
```bash
npm install papaparse @types/papaparse  # CSV parser
npm install react-color                  # Color picker
npm install @tanstack/react-query        # Data fetching (đã có trong codebase?)
```

### Backend dependencies cần thêm
```bash
go get github.com/srwiley/oksvg         # SVG rasterize → PNG (optional)
go get github.com/srwiley/rasterx
# hoặc dùng Inkscape CLI nếu có trên máy demo
```

### SVG Template Convention
- Kích thước cố định: `viewBox="0 0 1080 1440"` (portrait A4-ish)
- Dùng `{{.PrimaryColor}}` trong template Go để inject màu
- Font embed: `@import url('https://fonts.googleapis.com/css2?family=Noto+Sans')`

### CORS (Backend)
Thêm middleware CORS vào router:
```go
r.Use(cors.Handler(cors.Options{
    AllowedOrigins: []string{"http://localhost:3000"},
    AllowedMethods: []string{"GET", "POST", "OPTIONS"},
    AllowedHeaders: []string{"Content-Type"},
}))
```
Cần thêm dep: `go get github.com/rs/cors`

---

## Không làm trong Demo này

- ❌ Authentication / đăng nhập
- ❌ Database (Supabase/PostgreSQL)
- ❌ Lưu project / history
- ❌ Real-time collaboration
- ❌ LLM API thật (chỉ mock rule-based)
- ❌ Image generation API thật (chỉ placeholder)
- ❌ Canvas editor (Fabric.js)
