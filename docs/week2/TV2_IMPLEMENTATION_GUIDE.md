# Implementation guide — TV2 Week 2

Đối chiếu baseline `8a7c1bc`, ngày 2026-10-03. Owner TV2; reviewer TV1 cho FE/planner,
TV4 cho transaction. Các interface mới bên dưới là thiết kế triển khai; trạng thái
thực hiện và test được ghi riêng trong `reports/`.

## Thứ tự và branch

| Thứ tự | Ticket | Branch triển khai | Phụ thuộc |
|---|---|---|---|
| 1 | [TV2-01](tickets/W2-TV2-01.md) | `codex/w2-tv2-01-persistence-tests` | Baseline đã có |
| 2 | [TV2-03](tickets/W2-TV2-03.md) | `codex/w2-tv2-03-edit-operations` | Persistence contract và Save hiện tại |
| 3 | [TV2-02](tickets/W2-TV2-02.md) | `codex/w2-tv2-02-editor-integration` | TV1 auth + canvas |
| 4 | [TV2-04](tickets/W2-TV2-04.md) | `codex/w2-tv2-04-edit-planner` | Operation, editor host, TV1 provider |

Các branch xếp chồng theo thứ tự trên để giữ thay đổi mỗi task trong commit
riêng. Reviewer xem diff so với branch ngay trước; merge lần lượt hoặc rebase
sau khi dependency được nhận vào main. Báo cáo mỗi task ghi base và branch.

FE save đã có trên main qua lịch sử merge. Chỉ dẫn cũ “giữ FE ngoài main” trong
ticket phản ánh thời điểm lập kế hoạch; không reset main để tái hiện trạng thái
đó. Các thay đổi mới cần review trước merge. Viết guide không tự đóng ticket.

## Code dùng lại

| File từ repository root | Cách dùng |
|---|---|
| `backend/internal/editing/service.go` | Save, transaction và kiểm tra owner/revision/asset/locks |
| `backend/internal/editing/validator.go` | Parse DocumentSpec và ValidateLocks |
| `backend/internal/editing/handler.go` | Đăng ký route, decode, lỗi HTTP |
| `frontend/src/features/editor/persistence.ts` | Draft và saved revision duy nhất |
| `frontend/src/features/editor/hooks/useDocumentPersistence.ts` | Nối React vào store |
| `frontend/src/features/editor/api/documents.ts` | Inject shared authenticated fetch |
| `frontend/src/features/editor/components/DocumentSaveToolbar.tsx` | Save/reload/confirm discard |

Contract nền: [persistence](../contracts/editor-persistence.md),
[editing](../contracts/editing-contract.md), [spec chung](SHARED_SPEC.md).

## TV2-01 — Chốt kiểm thử persistence

1. Chạy unit/component, lint, typecheck và build từ frontend.
2. Cấu hình DB dev/test đã migrate; chạy browser integration qua Go. Đọc log để
   phân biệt PASS với SKIP. Vite test harness được Go dựng riêng, không cần route
   editor trên ứng dụng Next.
3. Xác nhận save/reload, tab B 409, cancel reload, reload xác nhận và network error
   giữ draft. DB assertion phải kiểm tra revision và số snapshot.
4. Ghi contract API/hook/state và giới hạn auth/canvas trong docs.
5. Ghi báo cáo và commit task; reviewer TV1 xác nhận trước khi đóng ticket.

```powershell
cd D:\DATN\frontend
npm.cmd test
npm.cmd run lint
npm.cmd run typecheck
npm.cmd run build
```

```powershell
cd D:\DATN\backend
# Cấu hình TEST_DATABASE_URL trong terminal tới DB dev/test đã migrate.
$env:RUN_BROWSER_TESTS = '1'
$env:PLAYWRIGHT_CHANNEL = 'chrome'
go test ./internal/integration -run TestEditorBrowserIntegration -count=1 -v
```

Npm trên Windows dùng `npm.cmd` khi execution policy chặn `npm.ps1`. Nếu build
không tải được Google Fonts, xử lý kết nối rồi chạy lại; không ghi lỗi đó là test pass.

## TV2-03 — Scoped replace_text

Tạo `operations.go`, tests và contract/schema/fixtures. Đăng ký
`POST /api/v1/projects/{id}/edit-operations` dưới RequireUser hiện có.

```json
{
  "baseRevision": 3,
  "targetId": "title-01",
  "operations": [
    {"type": "replace_text", "targetId": "title-01", "text": "Tiêu đề mới"}
  ]
}
```

Chỉ một operation; target bên trong phải trùng scope targetId. Scope do request
chọn trong project thuộc owner; không phải cơ chế cấp quyền theo element. Reject
field lạ, sai kiểu, thiếu text, nhiều operations và JSON dư. Empty string được
DocumentSpec cho phép; giới hạn 5000 Unicode code points, không NUL. Không tự
trim nội dung người dùng. Candidate giữ toàn bộ field khác, thứ tự layer và ID.

Thiết kế ưu tiên: tách helper commit nội bộ từ Save. Helper mở transaction,
khóa project đúng owner rồi document, kiểm tra baseRevision, parse current spec,
dựng candidate và validate; sau đó update document, insert snapshot, touch project
và commit. Save full-spec và ApplyOperation dùng cùng helper. Không gọi Save từ
bên trong transaction đã giữ lock vì sẽ mở transaction thứ hai.

Candidate của operation được clone từ current spec đã khóa; kiểm tra target tồn
tại, kind=text và content không khóa, rồi chỉ gán field text. Candidate vẫn qua
Parse/ValidateLocks/asset checks chung. Lỗi ở bất kỳ bước ghi nào phải rollback
document, snapshot và updated_at. Server là nơi duy nhất tăng revision.

| Kết quả | HTTP |
|---|---|
| Thành công | 200, DocumentSpec sau commit |
| JSON/field/type sai | 400 |
| Chưa xác thực | 401 |
| Project không tồn tại/khác owner | 404 |
| baseRevision cũ | 409 + error.currentRevision |
| Target/kind/scope/lock/text không hợp lệ | 422 |
| Body vượt 1 MiB | 413 |
| DB/snapshot lỗi | 500, message không chứa SQL/credential |

Test bắt buộc: deep compare mọi field ngoài target.text/revision; snapshot cũ bất
biến; owner A/B; target không tồn tại; shape/image; content lock; scope mismatch;
text tiếng Việt và Unicode boundary; malformed input; stale revision; hai request
cùng base chỉ một success; lỗi snapshot rollback updated_at và document.

Nếu refactor Save, chạy lại toàn bộ editing/project/version integration tests
để kiểm tra lock order và behavior cũ. Chưa cần migration cho task này.

## TV2-02 — Nối editor host

TV1 bàn giao canvas nhận `spec`, `readOnly`, `onChange(nextSpec)` và selection
`elementId`; auth bàn giao fetch ổn định, session identity và reauthenticate flow.
TV2 review round-trip của canvas và dùng một instance DocumentPersistence.

1. Editor host load theo projectId, render loading/error và toolbar.
2. Memoize API từ authenticated fetch, truyền vào useDocumentPersistence.
3. Canvas nhận draft/readOnly; onChange gọi updateDraft. Selection là state UI,
   không cần tạo bản sao document thứ hai.
4. Save thành công lấy spec server; saving/loading khóa edit. Error giữ draft.
5. 401 giữ editor mount và cho đăng nhập lại; 409 giữ draft, yêu cầu người dùng
   đối chiếu/tải mới. Chuyển project/sign-out có draft cần xác nhận.
6. Test hai tab, lỗi mạng, session hết hạn, response cũ khi chuyển project và
   readOnly trong khi save. Tải thất bại sau xác nhận vẫn phải giữ draft cũ.

Baseline hiện auth là stub 501, router được khởi tạo với authenticate=nil;
canvas và route project còn thiếu. Với quyền làm placeholder, tạo canvas adapter
tối thiểu và demo fixture ghi rõ trạng thái. Production transport tiếp tục dùng
API có auth; không đưa user giả vào runtime để làm pass nghiệm thu auth thật.
Demo placeholder chỉ chứng minh FE và contract. Báo cáo phải ghi dependency thật
còn chờ TV1; manual test login thật chỉ Done khi TV1 bàn giao.

## TV2-04 — Planner, preview và apply

Tạo `planner.go`, provider interface/test fake, endpoint
`POST /api/v1/projects/{id}/edit-proposals`, FE API và `EditProposalPanel`.

```json
{"baseRevision":3,"targetId":"title-01","instruction":"Rút gọn tiêu đề đã chọn"}
```

Response proposal có baseRevision, targetId, một replace_text và diff
`{targetId,field:"text",before,after}`. Diff do server dựng từ document và
operation đã validate. Giới hạn instruction 2000 Unicode code points; lệnh mơ hồ
hoặc ngoài phạm vi trả lỗi có code rõ để UI hướng dẫn nhập lại.

Backend kiểm tra owner/revision/target trước khi gọi provider; không giữ DB
transaction trong lúc chờ LLM. Provider chỉ trả dữ liệu có cấu trúc; parse strict,
kiểm tra operation type/scope/text và dựng diff ở server. Timeout/cancel/error
không ghi document. Nếu provider chưa có, dùng implementation fake inject trong
test hoặc demo có nhãn; cấu hình runtime thiếu provider trả lỗi rõ ràng.

UI chỉ tạo proposal khi document đã lưu, target text được chọn và không khóa.
Preview before/after nằm trong panel; Cancel không sửa canvas/draft/revision.
Nếu người dùng sửa draft hoặc đổi selection sau preview, vô hiệu hóa Apply và
yêu cầu tạo proposal lại. Đổi project hoặc response cũ không được gắn proposal
vào project mới. Apply gửi operation + baseRevision về endpoint TV2-03.

Thêm method apply vào persistence store để dùng chung pending/response checking/
accept/error với save. Chỉ accept documentId đúng và revision+1. Khi 409, giữ cả
proposal và draft; không tự sửa baseRevision rồi retry. Khi mất mạng sau POST,
commit có thể đã thành công: không tự phát lại, cho tải lại/đối chiếu.

Test fake provider đúng/sai JSON, nhiều operations, target khác, prompt injection,
layout/image ngoài scope, timeout; kiểm tra DB không đổi khi proposal/Cancel.
Test Apply revalidate locks/revision/owner, tampered payload, double-click và
error giữ draft. Real provider cần evidence riêng khi TV1 bàn giao.

## Báo cáo và bàn giao

Mỗi task tạo `docs/week2/reports/W2-TV2-XX.md`, ghi: branch/base; file và hành vi
đã thay đổi; lệnh test với PASS/FAIL/SKIP; manual steps và expected result;
mock/placeholder đang dùng; dependency còn thiếu; reviewer và trạng thái merge.
Evidence phải gắn đúng source được kiểm tra. Không tự đánh dấu reviewer đã duyệt.

Trước review: `git diff --check`, frontend gates cho thay đổi FE; `go test ./...`,
`go vet ./...` và DB integration cho thay đổi transaction. Các branch mới chỉ
commit source/tests/docs liên quan ticket. Không commit env, output build hoặc
browser traces chứa dữ liệu nhạy cảm.
