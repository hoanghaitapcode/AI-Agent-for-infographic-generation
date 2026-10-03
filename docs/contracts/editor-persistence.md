# Editor persistence

Contract cho `frontend/src/features/editor`; ngày đối chiếu source: 2026-10-03.

`DocumentPersistence` sở hữu duy nhất document đã lưu và draft. Canvas nhận
`draft` immutable; `onChange` gọi `updateDraft(nextSpec)`. Store deep-clone/freeze
và giữ `documentId`, `revision` của bản đã lưu. Canvas không tự tăng revision.

| Thành phần | Trách nhiệm |
|---|---|
| `api/documents.ts` | `createDocumentAPI(authenticatedFetch)`, GET/PUT same-origin, giải mã lỗi và response |
| `persistence.ts` | State machine, dirty, revision, cancel request và chống response cũ |
| `hooks/useDocumentPersistence.ts` | Vòng đời store theo project/API, subscribe và beforeunload |
| `components/DocumentSaveToolbar.tsx` | Lưu, trạng thái, xác nhận bỏ draft để tải bản mới |

`DocumentAPI.load(projectId, signal)` trả `DocumentSpec`.
`DocumentAPI.save(projectId, spec, signal)` gửi
`{baseRevision: spec.revision, spec}` và trả spec đã commit. API dùng `/api/v1`
qua Next rewrite; auth client chịu trách nhiệm cookie/token/CSRF, truyền signal
và giữ header của caller. Instance API phải ổn định qua render để tránh tạo lại
store và mất draft. Có thể dùng `useMemo` theo authenticated fetch ổn định.

| State/hành động | Hành vi |
|---|---|
| `loading`, `saving` | Canvas readOnly, không nhận chỉnh sửa hoặc request trùng |
| `updateDraft` | So sánh nội dung với saved spec để tính dirty, bỏ qua thứ tự key object |
| Save thành công | Chỉ accept đúng documentId và revision bằng revision đã gửi + 1 |
| `409` | Giữ draft, ghi currentRevision, chặn save tiếp; không tự retry |
| `401`, lỗi mạng, response sai | Giữ draft và báo lỗi; không tự chuyển trang làm mất draft |
| Reload khi dirty | Phải xác nhận; chỉ thay draft sau khi GET thành công |
| Unmount/chuyển project | Abort request và bỏ qua response về muộn |

`beforeunload` chỉ bảo vệ reload/đóng trang. Điều hướng client và sign-out cần
guard tại editor host. Draft hiện nằm trong memory: giữ draft khi 401 nghĩa là
giữ editor đang mount; flow đăng nhập lại cần tuân thủ điều này. Không hứa khôi
phục draft sau khi tab đã bị đóng.

State public: `phase`, `draft`, `savedRevision`, `dirty`, `error`,
`currentRevision`. Hook bổ sung `readOnly`, `canSave`, `updateDraft`, `save`,
`reload`. Các thao tác async trả boolean thành công. Component chỉ dùng public
API; không gọi hoặc sửa private `saved`/`accept`.

Khi bổ sung operation Apply, thêm public method trong store để bao trọn pending,
kiểm tra response, accept và lỗi giống save. Không gọi POST rồi tự gán state ở
panel. Chính sách Week 2: chỉ tạo/apply proposal trên document đã lưu; draft dirty
cần được lưu hoặc bỏ bằng xác nhận trước. Đây là quy tắc tích hợp đề xuất cho TV2-04.

## Kiểm thử

Unit/component: `npm.cmd test` từ `frontend`. Browser test hiện ở
`frontend/tests/browser/save.spec.ts`, được Go test
`TestEditorBrowserIntegration` tạo API và fixture riêng. Test chạy qua browser,
HTTP, PostgreSQL thật với identity chỉ dành cho test; UI test là textarea +
toolbar, chưa chứng minh auth/canvas sản phẩm.

Từ `backend`, sau khi cấu hình `TEST_DATABASE_URL` tới DB dev/test đã migrate:

```powershell
$env:RUN_BROWSER_TESTS = '1'
$env:PLAYWRIGHT_CHANNEL = 'chrome'
go test ./internal/integration -run TestEditorBrowserIntegration -count=1 -v
```

Phải thấy test PASS, không phải SKIP. Test tự tạo user/project riêng và dọn dữ
liệu đó khi kết thúc. Không dùng tài khoản seed để đăng nhập. Không đưa URL DB,
cookie hoặc token vào báo cáo.
