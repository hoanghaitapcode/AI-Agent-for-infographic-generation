# InfoCraft VI

InfoCraft VI là đồ án tạo và chỉnh sửa infographic tiếng Việt có cấu trúc. Repository được tách thành hai project độc lập:

```text
D:\DATN\
├── frontend/     # Next.js + React + TypeScript
├── backend/      # Go + chi + net/http
├── docs/         # Proposal, quy trình nhóm và hướng dẫn mở rộng
├── README.md
├── .gitignore
└── .editorconfig
```

Database, worker và AI chưa được bật trong starter hiện tại. Khi bắt đầu lưu dữ liệu, nhóm dùng **Supabase** cho PostgreSQL và Storage; không dùng Docker cho môi trường phát triển. Xem [docs/SETUP_LATER.md](docs/SETUP_LATER.md) và [docs/SUPABASE_SETUP.md](docs/SUPABASE_SETUP.md).

## Yêu cầu môi trường

- Node.js 24 LTS và npm 11+
- Go 1.27.1+
- Git

Không cần Supabase, Docker hoặc API key để chạy starter.

## Chạy frontend

```powershell
cd D:\DATN\frontend
npm install
npm run dev
```

Frontend chạy tại `http://localhost:3000`.

## Chạy backend

Mở terminal khác:

```powershell
cd D:\DATN\backend
go mod download
go run ./cmd/api
```

Backend chạy tại `http://127.0.0.1:18080`.

Kiểm tra endpoint: `GET http://127.0.0.1:18080/api/healthz`.

Frontend chuyển tiếp `/api/*` tới backend qua `frontend/next.config.ts`. Nếu đổi cổng backend, sửa `API_ADDR` trong terminal và `API_INTERNAL_URL` trong `frontend/.env.local`.

## Khi bật Supabase

Tạo một Supabase project cho môi trường phát triển, lấy Postgres connection string dạng pooler và đặt vào `backend/.env` (file này không commit). Go backend là nơi duy nhất truy cập database và Supabase Storage; không đưa `SUPABASE_SERVICE_ROLE_KEY` vào frontend. Các bước migration, seed, bucket và secret nằm trong [docs/SUPABASE_SETUP.md](docs/SUPABASE_SETUP.md).

## Cấu trúc hai project

```text
frontend/
├── package.json
├── README.md
├── node_modules/             # chỉ dependency JavaScript của frontend
├── src/app/                  # route và layout Next.js
├── src/components/           # component dùng chung
├── src/features/             # tính năng của TV1–TV4
└── src/lib/api/              # client gọi backend

backend/
├── go.mod
├── go.sum
├── cmd/api/main.go           # entrypoint Go
└── internal/                 # module của các tính năng
```

Frontend có `node_modules`; backend không có vì Go dùng `go.mod` và `go.sum`.

## Làm việc theo tính năng

| Thành viên | Frontend | Backend |
|---|---|---|
| TV1 | `frontend/src/features/projects`, `generation` | `backend/internal/projects`, `generation` |
| TV2 | `frontend/src/features/editor` | `backend/internal/editing` |
| TV3 | `frontend/src/features/images` | `backend/internal/images` |
| TV4 | `frontend/src/features/data-versions` | `backend/internal/datasets`, `versions` |

Mỗi thành viên làm cả React component, API Go, kiểm thử và tài liệu cho tính năng mình. Quy trình branch/review nằm trong [docs/TEAM_WORKFLOW.md](docs/TEAM_WORKFLOW.md).

## Kiểm tra trước khi tạo PR

Frontend:

```powershell
cd D:\DATN\frontend
npm run lint
npm run typecheck
npm run build
```

Backend:

```powershell
cd D:\DATN\backend
go test ./...
go vet ./...
```

Đọc thêm: [frontend/README.md](frontend/README.md), [backend/README.md](backend/README.md), [docs/SETUP_LATER.md](docs/SETUP_LATER.md).
