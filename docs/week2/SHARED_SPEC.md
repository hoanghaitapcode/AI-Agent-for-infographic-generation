# Spec chung tuần 2

Trạng thái: đề xuất cho việc mới, contract tuần 1 tiếp tục có hiệu lực. Mọi
endpoint tuần 2 bên dưới chỉ là mục tiêu ticket, chưa tồn tại trong runtime.

## Nền đã có

- [Schema](../database-schema.md), [Project API](../contracts/project-api.md),
  [Editing](../contracts/editing-contract.md), [Version read](../contracts/version-api.md).
- UUID cho user/project/document/asset/job; ID element ổn định theo JSON Schema.
- DocumentSpec v1: text/shape/image, 1080×1440 cho template tuần 2; chưa thêm chart kind.
- `httpserver.New(pool, authenticate)`; middleware verified account gọi
  `identity.WithUserID`. Không tin owner từ header/body. Non-owner trả 404; no-auth 401.
- FE gọi `/api/v1/...` qua same-origin rewrite; shared auth client do TV1 cung cấp.
- DB metadata ở Supabase; bytes ảnh ở FileStore có cấu hình đường dẫn bền vững.

## Cơ chế ghi bắt buộc dùng chung

Create project tạo r1 và snapshot. Save/edit/generate/apply-image/restore đều
phải kiểm tra owner, baseRevision, schema, asset và locks; tăng revision đúng 1,
ghi snapshot và updated_at cùng transaction. Không có writer JSONB thứ hai.

Hiện `editing.Service.Save` nhận full spec. TV2/TV4 có thể refactor helper nội bộ
để nhận operation/restore, nhưng giữ thứ tự khóa project → document và giữ nguyên
các test đã có. Đọc snapshot rồi gọi Save với expected baseRevision là hợp lệ;
transaction Save phải từ chối nếu current document đã đổi trong lúc chuẩn bị.

409 giữ draft/proposal; không gán revision mới rồi gửi lại tự động. Locks của
document hiện tại áp dụng cả restore: bản cũ không tự có quyền bỏ qua khóa mới.
Unlock là một save riêng. Xóa/chuyển thứ tự element đang khóa có thể bị chặn
theo contract hiện tại; UI phải giải thích điều đó.

## Handoff frontend

Một nguồn state document. Canvas nhận spec immutable, onChange phát spec mới và
tôn trọng readOnly; không sửa object bị freeze. Khi save thành công, thay state
bằng response từ server. Nếu dùng Zustand/TanStack Query sau này, có migration
state rõ ràng; không vừa giữ draft trong hook TV2 vừa tự lưu bản khác trong canvas.
Chuyển project/sign-out có draft phải xác nhận; beforeunload hiện chỉ bao phủ
rời/reload trang, chưa chặn mọi điều hướng client.

## Lỗi và contract

Envelope `{"error":{"code":"...","message":"..."}}`; conflict thêm
`currentRevision`. Giữ 400 request sai, 401 chưa xác thực, 404 không thấy/không sở
hữu, 409 revision/idempotency conflict, 413 quá lớn, 422 nghiệp vụ không hợp lệ,
500 lỗi nội bộ. Thêm 429/502/503 cho provider nếu cần và mô tả rõ trong spec module.
Các payload mới phải có fixture hợp lệ/sai và validation runtime; LLM output là
dữ liệu chưa tin cậy, không phải lệnh được phép thực thi trực tiếp.

## Definition of Done

- Acceptance của ticket pass, evidence gắn commit/PR và lệnh kiểm tra.
- Unit/integration/E2E đúng phạm vi; fixture/mock được ghi rõ, không gọi là provider thật.
- Auth/owner áp dụng cho cả đọc bytes ảnh, jobs, snapshot và export.
- Migration mới tăng số tiếp theo từ main; không sửa migration đã chạy; sqlc generate/vet.
- Test DB dùng fixture riêng; down/up chỉ trên DB disposable được cấu hình riêng.
- Không commit .env, key, build, node_modules, screenshot/log chứa bí mật.
- Reviewer xác nhận; PR và branch được push. Với FE cuối, còn phải chờ người dùng
  cho merge. Spec mới trong docs được chia sẻ cùng code.
