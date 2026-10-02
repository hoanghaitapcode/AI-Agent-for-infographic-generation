# Edit operations v1

POST `/api/v1/projects/{id}/edit-operations`, authentication và owner như Document API.
Request theo `schemas/edit-operation.schema.json`. Fixture hợp lệ và scope sai
nằm trong `fixtures/edit-operation-*.json`.

```json
{"baseRevision":3,"targetId":"title-01","operations":[{"type":"replace_text","targetId":"title-01","text":"Tiêu đề mới"}]}
```

Chỉ một replace_text; scope targetId và operation.targetId phải trùng. Target
phải tồn tại, kind=text, content không khóa. Empty string hợp lệ; tối đa 5000
Unicode code points, không NUL. Không trim text. Schema mô tả cấu trúc; Go
EditRequest.Validate kiểm tra thêm equality scope và ApplyToSpec kiểm tra document.
HTTP decoder reject field lạ và JSON dư, giới hạn body 1 MiB.

200 trả DocumentSpec sau commit với revision+1. Kể cả text bằng text cũ, request
hợp lệ vẫn là một commit mới. 400: JSON/type/field sai; 401: no identity; 404:
project khác owner/không tồn tại; 409 revision_conflict có currentRevision;
422 invalid_document: scope/target/kind/lock/text/revision không hợp lệ;
413: body quá lớn; 500: lỗi ghi đã rollback. Error envelope giữ giống PUT document.

Service.Save và ApplyOperations dùng chung commit helper: khóa project → document,
kiểm tra revision, dựng candidate, validate schema/locks/assets, update document,
insert snapshot, touch project và commit. Operation đọc current dưới lock. Chỉ
target.text thay đổi, cộng revision; project.updated_at được cập nhật. Snapshot
trước đó bất biến. Lỗi snapshot rollback toàn bộ.

ApplyToSpec trả candidate độc lập và TextDiff `{targetId,field,before,after}`;
planner dùng hàm này để kiểm tra proposal không ghi DB. Response operation chỉ
là DocumentSpec; diff proposal không được client dùng thay cho validation server.

Client giữ draft/proposal khi 409, không tự đổi baseRevision/retry. Nếu mạng lỗi
sau POST, kết quả commit có thể chưa biết: đối chiếu server trước thao tác tiếp.

Test: `go test ./internal/editing -count=1 -v`; cấu hình TEST_DATABASE_URL để
TestEditOperationsIntegration chạy thực tế thay vì SKIP.
