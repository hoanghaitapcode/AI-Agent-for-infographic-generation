# InfoCraft VI — Hướng dẫn triển khai Tuần 1

> **Cập nhật quyết định hạ tầng — 19/09/2026:** nhóm dùng Supabase cho PostgreSQL và Storage; không dùng Docker/Compose cho local hoặc demo. Dùng [docs/SUPABASE_SETUP.md](docs/SUPABASE_SETUP.md) cho kết nối, migration, seed, bucket và secrets.

> **Mục tiêu đến Ngày 5:** kết nối Supabase → ứng dụng chạy → lưu/mở được một document InfoCraft VI có text, shape và image. **GPTi2 thật chưa được gọi tuần này** — dùng mock adapter để tiết kiệm chi phí.
> Hướng dẫn này nói rõ **mỗi người làm gì, theo thứ tự nào**. Đọc từ đầu trước khi bắt đầu code.

**Stack:** Next.js App Router + React + TypeScript · Go + chi + pgx/sqlc · Supabase PostgreSQL + Storage · Goose migrations · Fabric.js · Zustand + TanStack Query · GitHub Actions.

---

## Thứ tự làm việc (đọc trước)

```
NGÀY 1  ── cả nhóm chạy song song, không ai phải đợi ──
  TV1: scaffold Next.js + Go router + DB connection     TV3: mock image adapter + AssetStore + upload endpoint
  TV2: schema + migration + Goose setup                 TV4: Supabase project + CI skeleton

NGÀY 2
  TV2: schema DONE (team review standup) → seed projects + Supabase project data
  TV1: Next.js shell + Fabric canvas spike (text tiếng Việt, font, load/unload)

NGÀY 3
  TV1: canvas DONE → build project list UI + create-project form trên mock data
  TV3: mock adapter DONE → asset store + endpoint lưu/lấy ảnh

NGÀY 5  (hard deadline cho các blocker)
  TV2: auth DONE, project/document APIs DONE → TV1 wire real API
  TV4: Supabase connection + CI green → TV1/TV3 wire backend thật
```

🔴 **Blocker:** `DB schema + migration` (TV2) và `Go router + Supabase Auth middleware` (TV1/TV4 BE). Cho đến khi xong, TV1 FE và TV3 dùng mock data/fixture.

---

# TV1 — Shell, Editor và Luồng tạo dự án

Bạn phụ trách **luồng đầu cuối đầu tiên**: từ màn hình danh sách dự án → form tạo dự án → canvas editor. Bắt đầu Ngày 1, làm BE (Go router + auth) trước, rồi bật sang FE canvas spike.

## TV1-1. Scaffold Next.js + Go router 🔴

### Frontend

```bash
cd frontend
npm install
npm run dev   # kiểm tra http://localhost:3000 lên được
```

Tạo cấu trúc feature đầu tiên:

```
frontend/src/
  app/
    layout.tsx           ← font Noto Sans + providers
    page.tsx             ← redirect → /projects
    (auth)/login/page.tsx
    projects/
      page.tsx           ← danh sách dự án
      [id]/page.tsx      ← editor
  features/projects/
    components/
      ProjectList.tsx
      CreateProjectDialog.tsx
    hooks/
      useProjects.ts     ← TanStack Query
  features/editor/
    components/
      EditorCanvas.tsx   ← Fabric spike (Ngày 2)
    lib/
      fabricAdapter.ts
  lib/api/
    client.ts            ← fetch wrapper gắn auth header
    health.ts
```

Kiểm tra font tiếng Việt **trước Ngày 2**:

```tsx
// app/layout.tsx — Google Fonts Noto Sans
import { Noto_Sans } from "next/font/google";
const notoSans = Noto_Sans({ subsets: ["vietnamese"], weight: ["400", "600"] });
```

### Backend Go — router và health endpoint

```bash
cd backend
go run ./cmd/api   # phải thấy: "api listening :8080"
```

`cmd/api/main.go` wires:

```go
r := chi.NewRouter()
r.Use(middleware.Logger)
r.Use(middleware.Recoverer)
r.Get("/health", healthHandler)

// Nhóm /api/v1 — đăng ký từng module trong tuần 1
r.Mount("/api/v1", v1Router())

http.ListenAndServe(":8080", r)
```

`internal/platform/` chứa: DB pool (`pgx`), Supabase Auth/JWT middleware và CORS middleware.

**Done khi:** `GET /health` trả `{"ok":true}`; FE fetch `/api/v1/health` thành công (ghi log ở console).

---

## TV1-2. Supabase Auth và middleware 🔴

Tuần 1 dùng Supabase Auth. FE đăng nhập qua Supabase Auth và gửi access token tới Go API:

```
POST /api/v1/auth/login   body: { email, password }
                          response: access token từ Supabase Auth
GET  /api/v1/auth/me      trả { userId, email } nếu JWT hợp lệ
POST /api/v1/auth/logout  FE kết thúc phiên Supabase Auth
```

Handler ở `internal/auth/handler.go`. Middleware `requireAuth` kiểm tra JWT issuer/audience/chữ ký và gắn `userId` vào context — dùng chung cho mọi route cần quyền.

Tạo user test trong Supabase Auth trước; `db/seed.sql` chỉ thêm mapping và project/document:

```sql
INSERT INTO users (id, auth_user_id, email)
VALUES ('user-seed-01', :'seed_auth_user_id', 'test@infocraft.local');
```

**Done khi:**
- Login form → access token → `/auth/me` trả đúng user.
- Route không có hoặc token hết hạn → 401.
- TV2 xác nhận schema `users`/mapping Supabase user khớp.

---

## TV1-3. Fabric.js canvas spike + EditorCanvas

```bash
cd frontend
npm install fabric
```

> ⚠️ Fabric.js chỉ chạy phía client. Dùng dynamic import để tránh lỗi SSR:

```tsx
// features/editor/components/EditorCanvas.tsx
"use client";
import dynamic from "next/dynamic";

const FabricCanvas = dynamic(() => import("./FabricCanvasInner"), { ssr: false });
```

Spike phải kiểm chứng **5 điều** trước Ngày 3:

1. Text tiếng Việt với font Noto Sans hiển thị đúng dấu.
2. Image layer alpha (PNG trong suốt) trên nền trắng.
3. Select, drag, resize một object.
4. `canvas.toJSON()` → parse lại → objects khớp.
5. `canvas.toDataURL("image/png")` → ảnh xuất được.

Ghi kết quả spike vào `docs/spike-fabric.md` (pass/fail từng điểm, phiên bản Fabric đang dùng, vấn đề còn lại).

**Done khi:** spike pass cả 5 điểm, commit `feat(editor): fabric canvas spike`.

---

## TV1-4. Project list UI + create-project form (Ngày 3–4)

Dùng mock data trước khi TV2's API sẵn:

```ts
// features/projects/hooks/useProjects.ts
const MOCK_PROJECTS = [
  { id: "p-01", name: "Quy trình đồ án", updatedAt: "2026-09-18" },
  { id: "p-02", name: "So sánh phương pháp", updatedAt: "2026-09-17" },
];
```

Layout:
- `/projects` → grid card dự án (tên, ngày cập nhật, nút mở/xóa).
- Dialog "Tạo dự án mới" → nhập tên → POST `/api/v1/projects` → navigate `/projects/:id`.
- `/projects/:id` → EditorCanvas với document seed (TV2 cung cấp fixture JSON).

**Done khi:** swap `MOCK_PROJECTS` → TanStack Query call thật là **một dòng thay đổi**; UI render giống nhau.

---

# TV2 — Schema, Migration và Document APIs 🔴

Bạn là đường găng. Làm theo thứ tự: **schema → migration → seed → project + document APIs**.

## TV2-1. Database schema + Goose migration 🔴

```bash
cd backend
go install github.com/pressly/goose/v3/cmd/goose@latest
```

Tạo file `db/migrations/00001_init.sql`:

```sql
-- +goose Up

CREATE TABLE users (
    id            TEXT PRIMARY KEY DEFAULT gen_random_uuid()::TEXT,
    auth_user_id  UUID UNIQUE NOT NULL REFERENCES auth.users(id) ON DELETE CASCADE,
    email         TEXT UNIQUE NOT NULL,
    created_at    TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE projects (
    id          TEXT PRIMARY KEY DEFAULT gen_random_uuid()::TEXT,
    owner_id    TEXT NOT NULL REFERENCES users(id) ON DELETE CASCADE,
    name        TEXT NOT NULL,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE documents (
    id          TEXT PRIMARY KEY DEFAULT gen_random_uuid()::TEXT,
    project_id  TEXT NOT NULL REFERENCES projects(id) ON DELETE CASCADE,
    revision    INT NOT NULL DEFAULT 1,
    spec        JSONB NOT NULL,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    updated_at  TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE document_versions (
    id          TEXT PRIMARY KEY DEFAULT gen_random_uuid()::TEXT,
    document_id TEXT NOT NULL REFERENCES documents(id) ON DELETE CASCADE,
    revision    INT NOT NULL,
    spec        JSONB NOT NULL,
    created_at  TIMESTAMPTZ DEFAULT NOW(),
    UNIQUE (document_id, revision)
);

CREATE TABLE assets (
    id           TEXT PRIMARY KEY DEFAULT gen_random_uuid()::TEXT,
    project_id   TEXT REFERENCES projects(id) ON DELETE SET NULL,
    content_hash TEXT NOT NULL,
    mime_type    TEXT NOT NULL,
    size_bytes   INT NOT NULL,
    storage_path TEXT NOT NULL,
    prompt       TEXT,
    created_at   TIMESTAMPTZ DEFAULT NOW()
);

CREATE TABLE jobs (
    id               TEXT PRIMARY KEY DEFAULT gen_random_uuid()::TEXT,
    document_id      TEXT REFERENCES documents(id),
    idempotency_key  TEXT UNIQUE NOT NULL,
    provider_job_id  TEXT,
    status           TEXT NOT NULL DEFAULT 'pending',
    target_id        TEXT,
    base_revision    INT,
    result_asset_id  TEXT REFERENCES assets(id),
    error_message    TEXT,
    created_at       TIMESTAMPTZ DEFAULT NOW(),
    updated_at       TIMESTAMPTZ DEFAULT NOW()
);

-- +goose Down
DROP TABLE IF EXISTS jobs;
DROP TABLE IF EXISTS assets;
DROP TABLE IF EXISTS document_versions;
DROP TABLE IF EXISTS documents;
DROP TABLE IF EXISTS projects;
DROP TABLE IF EXISTS users;
```

Chạy và commit:

```bash
goose -dir db/migrations postgres "$DATABASE_URL" up
git add db/ && git commit -m "feat(db): initial schema + goose migration"
```

**Done khi:** migration chạy clean trên DB trống; cả nhóm review model trong standup Ngày 2.

### ⚠️ Quyết định cần chốt với TV1 ngay hôm nay

**DocumentSpec revision check:** khi TV1 commit một operation, server kiểm tra `baseRevision == document.revision` trước khi lưu. Nếu revision lệch → 409 Conflict → FE retry với revision mới. Ghi vào `docs/specs/editing.md`.

---

## TV2-2. sqlc queries + project APIs

Thêm `db/queries/projects.sql`:

```sql
-- name: CreateProject :one
INSERT INTO projects (owner_id, name)
VALUES ($1, $2)
RETURNING *;

-- name: ListProjectsByOwner :many
SELECT id, name, updated_at
FROM projects
WHERE owner_id = $1
ORDER BY updated_at DESC;

-- name: GetProject :one
SELECT * FROM projects
WHERE id = $1 AND owner_id = $2;

-- name: DeleteProject :exec
DELETE FROM projects WHERE id = $1 AND owner_id = $2;
```

Chạy `sqlc generate` → code Go typesafe tự động.

Đăng ký routes ở `v1Router()`:

```
POST   /api/v1/projects           → tạo project
GET    /api/v1/projects           → danh sách (của owner)
GET    /api/v1/projects/:id       → chi tiết
DELETE /api/v1/projects/:id       → xóa
```

Mọi route kiểm tra JWT và quyền `owner_id`.

---

## TV2-3. Document APIs + DocumentSpec v1

Schema `DocumentSpec` là hợp đồng chung của cả nhóm. Chốt trước khi code:

```json
{
  "schemaVersion": 1,
  "documentId": "doc-01",
  "revision": 1,
  "canvas": { "width": 1080, "height": 1440 },
  "theme": { "font": "Noto Sans", "primary": "#126B5E" },
  "elements": [
    {
      "id": "title-01",
      "kind": "text",
      "role": "heading",
      "text": "Quy trình thực hiện đồ án",
      "frame": { "x": 80, "y": 60, "w": 920, "h": 100 },
      "style": { "fontSize": 32, "fontWeight": "600", "color": "#1A1A2E" },
      "locks": { "position": false, "size": false, "content": false }
    },
    {
      "id": "step-1-image",
      "kind": "image",
      "assetId": null,
      "frame": { "x": 640, "y": 200, "w": 360, "h": 360 }
    }
  ]
}
```

Lưu vào `contracts/schemas/document-spec.json`. **TV1, TV3, TV4 dựa vào file này** — không ai tự đổi mà không thông báo nhóm.

```
GET  /api/v1/projects/:id/document       → trả DocumentSpec hiện tại
PUT  /api/v1/projects/:id/document       → lưu spec mới, tăng revision, tạo version snapshot
GET  /api/v1/projects/:id/versions       → danh sách revision
GET  /api/v1/projects/:id/versions/:rev  → spec của revision cụ thể
```

**Done khi:** TV1 có thể GET document của project seed → canvas render đúng; PUT document → lưu version.

---

## TV2-4. Seed + fixture cho cả nhóm

`db/seed.sql` (chạy sau migration). Tài khoản được tạo trước trong Supabase Auth; không lưu password hash trong database ứng dụng. Đặt UUID Auth vào biến psql `seed_auth_user_id` khi chạy seed.

```sql
-- user profile mapping; Auth user đã tạo trong Supabase Dashboard
INSERT INTO users (id, auth_user_id, email)
VALUES (
  'user-seed-01',
  :'seed_auth_user_id',
  'test@infocraft.local'
);

-- project seed
INSERT INTO projects (id, owner_id, name)
VALUES ('proj-seed-01', 'user-seed-01', 'Quy trình thực hiện đồ án');

-- document seed
INSERT INTO documents (id, project_id, revision, spec)
VALUES (
  'doc-seed-01',
  'proj-seed-01',
  1,
  '{"schemaVersion":1,"documentId":"doc-seed-01","revision":1,"canvas":{"width":1080,"height":1440},"theme":{"font":"Noto Sans","primary":"#126B5E"},"elements":[]}'
);
```

Tạo test account trong Supabase Auth (email `test@infocraft.local`, mật khẩu local chỉ dùng cho dev), rồi chạy:
```
psql "$DATABASE_URL" --set seed_auth_user_id="<UUID Auth user>" -f db/seed.sql
```

**Done khi:** Supabase project → `goose up` → seed với Auth UUID → project + document tồn tại; TV1 đăng nhập qua Supabase Auth được.

---

# TV3 — Mock Image Adapter và Asset Service

Cả hai việc của bạn **độc lập hoàn toàn** — bắt đầu Ngày 1, không cần đợi TV2.

> 💰 **Tuần này không gọi GPTi2 thật.** Mục tiêu là xây xong interface + luồng upload/lưu/serve asset. Khi nhóm sẵn sàng chi ngân sách, chỉ cần swap `MockAdapter` → `GPTi2Adapter` mà không đụng phần còn lại.

## TV3-1. Định nghĩa Adapter interface + MockAdapter

Đây là interface duy nhất mà phần còn lại của hệ thống dùng. Ghi ở `internal/images/adapter.go`:

```go
package images

import "context"

type GenerateRequest struct {
    Prompt         string
    IdempotencyKey string
    Reference      []byte // nil nếu không có ảnh tham chiếu
}

type GenerateResult struct {
    ProviderJobID string
    Status        string // "pending" | "done" | "failed"
    ImageBytes    []byte // non-nil khi Status == "done"
    Error         string
}

// ImageAdapter là contract duy nhất — không ai gọi provider trực tiếp ngoài implementation.
type ImageAdapter interface {
    Submit(ctx context.Context, req GenerateRequest) (GenerateResult, error)
    Poll(ctx context.Context, providerJobID string) (GenerateResult, error)
}
```

Triển khai `MockAdapter` ở `internal/images/mock/adapter.go`:

```go
package mock

import (
    "context"
    "fmt"
    "time"

    "github.com/<org>/infocraft/internal/images"
)

// MockAdapter trả về một ảnh placeholder tĩnh, không gọi API thật.
// Swap sang GPTi2Adapter khi nhóm sẵn sàng chi ngân sách.
type MockAdapter struct{}

const placeholderPNG = "backend/testdata/placeholder.png" // ảnh 360x360 có sẵn trong repo

func (m *MockAdapter) Submit(ctx context.Context, req images.GenerateRequest) (images.GenerateResult, error) {
    // Giả lập async: trả "pending" ngay, Poll sẽ trả "done"
    jobID := fmt.Sprintf("mock-%s-%d", req.IdempotencyKey, time.Now().UnixMilli())
    return images.GenerateResult{
        ProviderJobID: jobID,
        Status:        "pending",
    }, nil
}

func (m *MockAdapter) Poll(ctx context.Context, providerJobID string) (images.GenerateResult, error) {
    // Đọc placeholder PNG từ testdata
    data, err := os.ReadFile(placeholderPNG)
    if err != nil {
        return images.GenerateResult{Status: "failed", Error: err.Error()}, nil
    }
    return images.GenerateResult{
        ProviderJobID: providerJobID,
        Status:        "done",
        ImageBytes:    data,
    }, nil
}
```

Thêm `backend/testdata/placeholder.png` vào repo — một file PNG 360×360 màu xám nhạt (có thể dùng bất kỳ ảnh PNG nhỏ nào, miễn là commit được).

**Done khi:** `MockAdapter` compile được và `Poll` trả bytes PNG hợp lệ trong unit test.

---

## TV3-2. AssetStore interface + endpoint

Định nghĩa interface ở `internal/images/store.go`:

```go
type AssetStore interface {
    Save(ctx context.Context, contentHash, mimeType string, data []byte) (storagePath string, err error)
    Load(ctx context.Context, storagePath string) ([]byte, error)
    URL(storagePath string) string
}

// SupabaseStore implements AssetStore qua Supabase Storage private bucket.
// Bytes không nằm trong PostgreSQL; database chỉ giữ metadata và storage_path.
type SupabaseStore struct {
    ProjectURL string
    Bucket     string
    ServiceKey string // chỉ ở backend
}
```

Endpoints:

```
POST /api/v1/assets/upload    multipart → lưu file → trả { assetId, url }
GET  /api/v1/assets/:id       → serve bytes (kiểm tra quyền project)
```

Lưu metadata vào bảng `assets` (contentHash, storagePath, mimeType, sizeBytes).

**Done khi:**
- Upload một PNG → nhận `assetId`.
- `GET /assets/:id` trả bytes đúng.
- TV1 có thể gắn `assetId` vào element `kind: image` trong DocumentSpec.

---

## TV3-3. Wiring MockAdapter vào job handler

Ở `cmd/api/main.go` (hoặc dependency injection root), khởi tạo `MockAdapter` và truyền vào image service:

```go
var imgAdapter images.ImageAdapter
if os.Getenv("GPTI2_API_KEY") != "" {
    // TODO Tuần sau: imgAdapter = gpti2.NewAdapter(os.Getenv("GPTI2_API_KEY"))
    // Hiện tại vẫn dùng mock dù có key, để tránh tốn tiền
    imgAdapter = &mock.MockAdapter{}
} else {
    imgAdapter = &mock.MockAdapter{}
}
```

Endpoint "sinh minh họa" (dùng mock trong tuần 1):

```
POST /api/v1/projects/:id/images/generate
  body: { targetElementId, prompt, idempotencyKey }
  → tạo job record trong DB (status: pending)
  → gọi adapter.Submit() → lưu providerJobID
  → trả { jobId, status: "pending" }

GET /api/v1/jobs/:jobId
  → gọi adapter.Poll() nếu status còn pending
  → khi done: lưu asset, trả { status: "done", assetId, assetUrl }
```

FE TV1 poll `GET /jobs/:jobId` mỗi 2 giây → khi `status == "done"` → cập nhật element `assetId` → canvas render ảnh placeholder.

> **Cũng trong tuần này:** bắt đầu draft spec ở `docs/specs/image-generation.md` — mô tả flow, error scenario, idempotency, retry logic. Khi swap adapter thật, doc này sẽ là checklist để xác nhận behavior không đổi.

---

# TV4 — Infrastructure: Supabase, CI và Environment

Cả việc của bạn **độc lập hoàn toàn** — bắt đầu Ngày 1, không đợi ai.

## TV4-1. Supabase project + backend environment 🔴

Tạo Supabase project `dev`, lấy connection string Session pooler, tạo bucket Storage private `assets`, và lưu các biến trong `backend/.env`. Go backend là nơi duy nhất truy cập database/Storage. Không tạo `deploy/docker-compose.yml`, Dockerfile hoặc PostgreSQL local cho dự án này. Chi tiết lệnh nằm trong [docs/SUPABASE_SETUP.md](docs/SUPABASE_SETUP.md).

**Done khi:** backend kết nối được Supabase, `goose status/up` chạy sạch trên project test, bucket `assets` tồn tại ở chế độ private, và `curl http://localhost:18080/api/healthz` trả 200.

---

## TV4-2. Local run và CI cho Backend/Frontend

Không tạo Dockerfile. FE và Go chạy trực tiếp trên máy phát triển; CI chạy lint, typecheck, build, Go test/vet và migration/integration test trên Supabase project test với GitHub Actions Secrets. Reverse proxy chỉ thêm khi nhóm triển khai host và không phải dependency của tuần 1.

CI không build Docker image. GitHub Actions chạy FE/Go trực tiếp, dùng Supabase project test và secrets cho `DATABASE_URL`, Auth và Storage; service role key chỉ nằm trong Actions Secrets.

---

## TV4-3. CI skeleton (GitHub Actions)

GitHub Actions chạy FE/Go trực tiếp. Các secret `DATABASE_URL`, `SUPABASE_URL` và `SUPABASE_SERVICE_ROLE_KEY` lấy từ Supabase project test; không tạo PostgreSQL service container trong CI. Job backend chạy `go vet`, `go test` và migration/integration test; job frontend chạy `npm ci`, lint, typecheck và build.

**Done khi:** push lên main → CI chạy xanh; PR fail lint hoặc typecheck → CI đỏ.

---

## TV4-4. `.env.example` và README setup

`backend/.env.example`:

```
API_ADDR=127.0.0.1:18080
DATABASE_URL=postgresql://...supabase...?...sslmode=require
SUPABASE_URL=https://<project-ref>.supabase.co
SUPABASE_SERVICE_ROLE_KEY=
SUPABASE_STORAGE_BUCKET=assets
```

Cập nhật `README.md` — section "Chạy local":

```markdown
## Chạy local

### Bước 1: tạo Supabase project và nạp biến môi trường
# Tạo backend/.env theo docs/SUPABASE_SETUP.md

### Bước 2: migrate + seed trên Supabase project test/dev
cd backend && goose -dir db/migrations postgres "$DATABASE_URL" up
psql "$DATABASE_URL" --set seed_auth_user_id="<UUID Auth user>" -f db/seed.sql

### Bước 3: chạy FE/BE trực tiếp
cd backend && go run ./cmd/api
cd frontend && npm run dev

### Test account
Tạo trong Supabase Auth; không ghi password thật vào repository.
```

> **Cũng trong tuần này:** bắt đầu draft `docs/specs/versioning.md` — mô tả snapshot/restore flow, revision conflict. TV2 và TV1 cần doc này cho version history UI.

---

# Hợp đồng chốt Ngày 1 (cả nhóm cùng làm)

Họp 30 phút Ngày 1 để chốt các interface sau. Ghi vào `contracts/`:

| File | Ai dẫn | Nội dung |
|---|---|---|
| `contracts/schemas/document-spec.json` | TV2 | DocumentSpec JSON Schema v1 |
| `contracts/openapi.yaml` | TV1 + TV2 | HTTP endpoints, request/response shapes |
| `contracts/fixtures/project-seed.json` | TV2 | Fixture project + document cho TV1/TV3 dùng khi API chưa xong |
| `contracts/fixtures/asset-sample.png` | TV3 | Asset mẫu để TV1 test image layer |

Schema thay đổi phải thông báo toàn nhóm và cập nhật fixture + code trong cùng PR.

---

# Tài liệu Blueprint (cả nhóm, song song — mục tiêu ~70% đến Ngày 5)

| File | Phụ trách | Nội dung |
|---|---|---|
| `docs/proposal.md` | Người có thời gian | Bài toán, mục tiêu, phạm vi, rủi ro |
| `docs/design.md` → Kiến trúc hệ thống | TV4 | C4 L1 + L2, HLA diagram (Mermaid) |
| `docs/design.md` → Database + DocumentSpec | TV2 | ERD, schema rationale, revision model |
| `docs/specs/editing.md` | TV1 + TV2 | Operation types, revision check, conflict resolution |
| `docs/specs/image-generation.md` | TV3 | GPTi2 flow, idempotency, retry, asset lifecycle |
| `docs/specs/versioning.md` | TV4 | Snapshot/restore, diff model |
| `docs/spike-fabric.md` | TV1 | Kết quả spike Fabric.js (5 điểm) |
| `docs/specs/image-generation.md` | TV3 | Flow sinh ảnh, interface adapter, mock → real swap plan |

Mỗi spec phải có: **Mô tả / Luồng chính / Kịch bản lỗi / Ràng buộc / Tiêu chí nghiệm thu**.
Dùng Mermaid cho diagram để render được trên GitHub.

---

# Cổng nghiệm thu Ngày 5 (chạy cùng nhau)

1. Checkout sạch + `.env` Supabase hợp lệ → FE/Go chạy được, không cần Docker.
2. `goose up` + seed với UUID Auth trên Supabase project test → project seed + user mapping tồn tại.
3. Login bằng tài khoản Supabase Auth → vào `/projects` → thấy project seed.
4. Mở project → editor render canvas với document seed (text tiếng Việt hiển thị đúng dấu).
5. Upload một ảnh → asset được lưu → element `kind: image` trong document dùng được assetId.
6. Lưu document → revision tăng → version snapshot tồn tại trong DB.
7. CI xanh trên nhánh main.
8. Blueprint diagrams render trên GitHub; `docs/specs/image-generation.md` draft xong với mock flow.

Nếu tất cả 8 điểm pass → Tuần 1 xong, Tuần 2 (LLM + content spec + edit operations + quyết định thời điểm bật GPTi2 thật) bắt đầu clean.

---

## Ghép cặp Tuần 1

| Cặp | Điểm cần trao đổi |
|---|---|
| TV1 ↔ TV2 | DocumentSpec shape, Supabase Auth, revision check; TV2 cung cấp fixture cho TV1 sớm nhất có thể |
| TV3 ↔ TV4 | Asset endpoint TV3 build → TV4 wire vào Supabase Storage bucket private; spike log TV3 ảnh hưởng job table design của TV4 |

Vướng interface quá **1 ngày** → báo cả nhóm ngay, không tự giải quyết im lặng.
