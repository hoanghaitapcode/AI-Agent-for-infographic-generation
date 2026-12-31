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

## AI Agent local

InfoCraft hỗ trợ kết nối Codex CLI, Gemini CLI, Claude Code và Sign in with ChatGPT trên máy người dùng. Chạy **backend Go và frontend như bình thường** (xem hướng dẫn phía trên). Mở mục **AI Agent** trong dashboard. Các API agent dùng chung backend Go qua /api/agents/*; không cần tiến trình Node companion, port 4179 hoặc token MCP.

Agent chỉ được bật ở backend development lắng nghe loopback; yêu cầu đăng nhập InfoCraft để tách workspace giữa các tài khoản. CLI đăng nhập bằng cơ chế chính thức của nhà cung cấp. Template, style và skill được đóng gói từ repo vào backend và gửi vào context khi bắt đầu hội thoại. Workspace mới lưu tại backend/.runtime/agents/workspaces; workspace cũ của Node được giữ nguyên và mở lại khi truy cập lịch sử cùng chat ID. Với run lưu lịch sử SQLite, backend thử xuất PNG từ SVG/HTML bằng Chromium cục bộ (Chrome/Edge; có thể đặt INFOCRAFT_CHROMIUM_BIN) ngay cả khi người dùng rời trang. Nếu SVG chưa có PNG, trình duyệt có thể xuất bằng canvas sau khi nhận kết quả; vẫn có nút xuất thủ công. ChatGPT OAuth sử dụng CODEX_HOME riêng trong backend/.runtime/agents/codex-oauth, không ghi phiên mới vào Recent của Codex Desktop. Agent không tự thử lặp các lệnh xuất ảnh; InfoCraft dừng các lần rasterize liên tiếp sau khi đã có nguồn SVG hoàn chỉnh. Không cần chạy thêm dịch vụ render. Ba chế độ tạo ảnh trong khung chat: **Auto** (mặc định, tự chọn vector hoặc imagegen native khi khả dụng), **SVG/HTML** (thiết kế vector và xuất PNG) và **AI Image Generation** (chỉ tạo ảnh thật bằng imagegen native của Codex CLI). Chế độ AI cần CLI đã đăng nhập, app-server, workspace có quyền ghi và tài khoản/model được cấp công cụ imagegen. Backend nhận thông báo imageGeneration của Codex, import PNG/JPEG vào artifacts/ và trả preview trong chat; không tự gọi Images API, không cần API key riêng hay MCP. Nếu công cụ không khả dụng, chế độ AI báo rõ và không xuất SVG/HTML thành ảnh thay thế. ChatGPT OAuth chỉ dùng Auto/vector vì luồng này chưa hỗ trợ imagegen native. Các request cũ không gửi outputMode vẫn có thể dùng tùy chọn MINI_IMAGE_API_KEY theo cấu hình tương thích; các chế độ mới không sử dụng key này.

AI Agent mặc định hiểu chủ đề hoặc yêu cầu tạo ảnh chung là yêu cầu thiết kế infographic; câu hỏi thông thường vẫn được trả lời trực tiếp và các yêu cầu định dạng khác rõ ràng vẫn được tôn trọng. File panel chỉ hiển thị sản phẩm trong `artifacts/`, tệp đính kèm trong `uploads/` và tệp kết quả cũ ở thư mục gốc. Thư mục profile/cache/preview kỹ thuật không được duyệt; dữ liệu cũ không bị xóa. Native thread ID được lưu theo tài khoản InfoCraft, chat ID và agent trong SQLite cục bộ `backend/.runtime/agents/agent.sqlite` (không lưu token). Các mapping JSON cũ tại `backend/.runtime/agents/sessions` được import khi truy cập lần đầu, giữ nguyên file nguồn. Mapping theo kết nối và con trỏ lần dùng cuối được ghi trong cùng transaction. Khi mở lịch sử, backend resume thread cũ kể cả sau khi restart hoặc đổi model/effort; nếu mất liên kết, Codex app-server tìm thread đúng workspace và đối chiếu lịch sử khi cần. Nếu không xác định được, chỉ bắt đầu thread mới khi người dùng chọn rõ ràng. ChatGPT OAuth lưu client ID và subject đã xác minh để dùng lại đăng ký sau khi login lại; token vẫn chỉ lưu trong RAM. Mỗi conversation InfoCraft giữ chat ID, lịch sử và workspace độc lập với native thread; metadata thread được lưu riêng theo agent và định danh kết nối. Đăng nhập lại cùng đăng ký OAuth sẽ resume thread cũ. Nếu người dùng chọn kết nối/tài khoản khác, gửi tiếp lịch sử đang hiển thị vào thread tương ứng (chỉ tạo thread riêng khi đã xác nhận không có native thread của kết nối mới); không đọc hay dùng thread của tài khoản trước. Khi quay lại kết nối cũ, mapping cũ vẫn được giữ. Nếu thiếu mapping của cùng kết nối hoặc có nhiều thread không thể phân biệt, cần xác nhận thủ công thay vì tạo trùng. Mở History giữ kết nối đang được người dùng chủ động chọn nếu đã sẵn sàng.

Luồng Codex xử lý lỗi quá tải model theo mã lỗi app-server: dừng ngay lượt chạy thay vì chờ backoff dài. Lỗi kết nối tạm thời có tối đa 25 giây mỗi đợt reconnect và dừng ở thông báo retry thứ ba nếu chưa có tiến triển thực sự; token counters không gia hạn thời gian này. Trình duyệt cũng giới hạn chờ stream (35 giây cho reconnect, 150 giây nếu không có dữ liệu). Khi dừng, draft, artifacts và native thread ID được giữ để người dùng gửi lại thủ công; InfoCraft không tự gọi model khác hoặc tự gửi lại prompt.

Biến môi trường tùy chọn: CODEX_BIN, AGENT_CLAUDE_BIN, AGENT_GEMINI_BIN, CODEX_TRANSPORT (app-server/exec-json/auto), MINI_CODEX_SANDBOX (mặc định workspace-write), INFOCRAFT_AGENT_RUNTIME, INFOCRAFT_AGENT_SKILLS_DIR.

### Lịch sử AI Agent cục bộ (SQLite)

Backend Go tự mở/tạo `backend/.runtime/agents/agent.sqlite` (hoặc trong `INFOCRAFT_AGENT_RUNTIME`) bằng driver SQLite thuần Go. Không cần Docker, PostgreSQL migration, port mới hay Node companion. Không đưa nội dung chat lên Supabase. Schema SQLite tự nâng cấp qua `PRAGMA user_version`; các file `agent.sqlite-wal`/`agent.sqlite-shm` có thể xuất hiện trong lúc chạy.

- `agent_chats` và `agent_messages`: metadata và từng tin nhắn hoàn chỉnh, theo tài khoản InfoCraft và chat ID.
- `agent_sessions`: mapping native session, kể cả từng kết nối OAuth.
- `agent_runs` và `agent_run_events`: prompt, trạng thái, kết quả và sự kiện streaming của từng run.
- Lần đầu vào AI Agent, frontend import những chat LocalStorage chưa có trong SQLite. Không xóa bản sao LocalStorage hoặc ghi đè chat đã tồn tại. Workspace/ảnh giữ nguyên đường dẫn. Sau import, transcript DB là nguồn chính; gửi lượt mới chỉ cần prompt mới và số tin nhắn kỳ vọng.
- Refresh/rời trang không tự hủy run: khi mở lại chat có thể đọc event đã lưu qua run ID và cursor. Stop gửi yêu cầu cancel tới backend. Nếu backend bị dừng/restart, run chưa kết thúc được đánh dấu interrupted, giữ bản nháp và phần trả lời đã ghi; không tự chạy lại để tránh lặp tác vụ.
- Nếu không thể resume native thread, vẫn giữ chính sách yêu cầu xác nhận tiếp tục bằng thread mới; không tự tạo thread mới chỉ vì lỗi resume.
- Agent service vẫn chạy local/development, một lượt agent hoạt động mỗi lần. Sao lưu cả thư mục runtime khi backend đã dừng để giữ đồng bộ SQLite và workspace; không chỉ copy file SQLite đang có WAL chưa checkpoint. PostgreSQL/Supabase không cần migration cho tính năng này.
