# PR #8 — giải quyết conflict với main

Ngày: 2026-10-03. Branch: `codex/w2-tv2-01-persistence-tests`.

## Phạm vi

PR #9, #10 và #11 đã được merge vào chuỗi branch, nên head PR #8
(`dbbb8b7`) hiện chứa toàn bộ bốn task TV2, không còn chỉ là tài liệu TV2-01.
Merge `origin/main` tại `42e241e` vào branch PR #8, giữ lịch sử hai bên;
không rebase/force-push và không merge PR vào main.

## Quyết định giải quyết conflict

- `backend/.env.example`: giữ cấu hình session/DB của main và cấu hình planner mock của TV2.
- `backend/cmd/api/main.go`: truyền middleware session thật vào router có text provider;
  không giữ `authenticate=nil` của baseline TV2.
- `backend/internal/platform/httpserver/router.go`: giữ auth/CSRF của TV1,
  cùng service editing cho operation/planner TV2 và restore TV4.
- `frontend/src/app/projects/page.tsx`: giữ kiểm tra session, redirect login và logout
  của TV1; thêm lối vào demo với nhãn dữ liệu chỉ lưu ở trình duyệt.

Regression bổ sung kiểm tra registration của edit-operations/edit-proposals/restore,
401 khi thiếu identity và 403 khi Origin không tin cậy. Browser demo dùng fixture
`/auth/me` riêng để kiểm tra UI, không thay thế kiểm thử session thật. Proxy Vite
chỉ dành cho test dùng Origin của frontend được tin cậy, không nới CSRF production.

## Kết quả xác minh

- `go test ./...` và `go vet ./...`: pass; DB/browser opt-in không chạy trong lệnh này.
- `npm.cmd test`: 80 tests / 16 files pass.
- `npm.cmd run lint`: không có lỗi; 2 cảnh báo `no-img-element` có sẵn trong ImageGenerationPanel.
- `npm.cmd run typecheck` và `npm.cmd run build`: pass.
- Production browser demo E2E: 2 tests pass (401 chuyển login;
  Projects với fixture session mở demo, save/reload/conflict/preview/cancel/Apply).
- Thử chạy PostgreSQL regression + browser DB: không kết nối được TEST_DATABASE_URL
  ở bước Ping, chưa chạy assertions DB. Không chạy migration hay thay đổi schema.

Các báo cáo TV2 trước đó là evidence của baseline cũ. Bản merge này đã nối middleware
auth thật nhưng chưa xác minh lại luồng session + DB thực tế. Canvas vẫn dùng placeholder,
planner vẫn dùng mock nếu được bật; chưa mở rộng phạm vi sang tích hợp canvas/LLM thật.
