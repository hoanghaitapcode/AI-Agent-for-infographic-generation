# S4-07 · Sinh ảnh từ dàn ý đã duyệt (SCRUM-49)

Một dàn ý đã duyệt tạo 1–5 ảnh, mỗi trang một ảnh trong một artifact mới. Tài liệu này mô tả phần đã làm, điểm nối với S4-06 và cách kiểm thử.

## Trạng thái

- Đã có: compiler prompt, cấp phát batch nguyên tử, coordinator, bốn endpoint theo ticket, giao diện theo dõi và lưu ảnh, test đơn vị, test PostgreSQL và test trình duyệt bằng fixture HTTP.
- Chưa có: nguồn dàn ý đã duyệt. S4-05 và S4-06 chưa được merge nên backend chưa có nơi đọc dàn ý. Cho tới khi nối xong, `generationBatch.enabled` là `false`, giao diện không hiện nút tạo ảnh và `POST generation-batches` trả `503 generation_unavailable`.
- Chưa chạy: smoke test với nhà cung cấp ảnh thật. Phần này thuộc S4-08.

Trang đặc tả trên Confluence không đọc được bằng tài khoản thực hiện, nên kiểu dữ liệu và tên mã lỗi dưới đây được suy ra từ mô tả trên Jira của SCRUM-47, 48 và 49. Cần đối chiếu với contract §4 trước khi nghiệm thu.

## Điểm nối với S4-06

Backend đọc dàn ý qua một interface trong `backend/internal/planning/batch_service.go`:

```go
type ApprovedOutlineSource interface {
    ApprovedOutline(ctx context.Context, db dbgen.DBTX, projectID, artifactID, outlineID pgtype.UUID) (ApprovedOutline, error)
}
```

- `db` là transaction của lệnh tạo batch. Hãy đọc snapshot qua `db` để cùng một khóa project với phần cấp phát.
- Trả `pgx.ErrNoRows` khi không có snapshot.
- `ApprovedOutline` chỉ gồm các trường batch cần: `id`, `status`, `contentHash`, `sourceId`, `briefId`, `analysisId`, `directionSetId`, `directionId`, `style`, `palette`, `pages[].id/title/sections[]`, và `sections[].heading/text/preservedFactIds`. Tên trường JSON theo mô tả Outline, nên snapshot của S4-06 giải mã thẳng vào struct này.
- Truyền implementation vào `httpserver.Adapters.ApprovedOutlines` trong `cmd/api/main.go`.

Batch không tự tính lại `contentHash`. Nó so chuỗi client gửi với `contentHash` trong snapshot và so `approved_outline_id` của workspace với ID client gửi.

Phía giao diện, panel gọi `GET P/outlines/{outlineId}` và cần `outline.id`, `outline.status`, `outline.contentHash`, `outline.pages[].id/title`. Khi endpoint này trả lỗi, panel chỉ hiển thị batch đã có.

## API

`P` là `/api/v1/projects/{id}/artifacts/{artifactId}/planning`, với artifact là artifact chứa dàn ý.

| Thao tác | Input | Kết quả |
| --- | --- | --- |
| `POST P/generation-batches` | `approvedOutlineId`, `contentHash`, `baseWorkspaceVersion`, `idempotencyKey` | `202 {batch}` |
| `GET P/generation-batches/{batchId}` | | `200 {batch}` |
| `GET P/generation-batches?limit=1` | | `200 {items}`, mới nhất trước. Thêm ngoài ticket để giao diện tìm lại batch sau khi tải lại trang. |
| `POST P/generation-batches/{batchId}/controls` | `action`, `pageId`, `idempotencyKey` | `200 {batch}` |
| `POST P/generation-batches/{batchId}/pages/{pageId}/apply` | `baseRevision`, `idempotencyKey` | `200 {batch, document}` |

`GET P/workspace` trả thêm `generationBatch: {enabled, providerMode, maxPages, compilerVersion}`.

Mã lỗi chính:

| Mã | HTTP | Khi nào |
| --- | --- | --- |
| `generation_unavailable` | 503 | Tính năng tắt, chưa có nguồn dàn ý hoặc nhà cung cấp ảnh không khả dụng |
| `outline_not_approved` | 422 | Workspace chưa có dàn ý đã duyệt |
| `approval_stale` | 409 | ID hoặc hash không khớp bản đang duyệt |
| `workspace_conflict` | 409 | `baseWorkspaceVersion` cũ |
| `prompt_budget_exceeded` | 422 | Prompt một trang vượt 2.000 code point. `details.pageId` chỉ trang đó |
| `batch_active` | 409 | Project đang có batch chưa kết thúc. `details.batchId` chỉ batch đó |
| `idempotency_conflict` | 409 | Cùng key, khác payload |
| `unknown_outcome_pending` | 409 | `resume` hoặc `retry_page` khi còn trang chưa rõ kết quả |
| `attempt_limit_reached` | 409 | Trang đã thử 3 lần |
| `batch_closed` | 409 | Batch đã xong hoặc đã kết thúc |
| `page_not_ready` | 409 | Lưu ảnh của trang chưa có ảnh |
| `revision_conflict` | 409 | Artifact đầu ra đã đổi revision. `details.currentRevision` |
| `target_locked` | 409 | Khung ảnh đang khóa nội dung |
| `target_unavailable` | 409 | Artifact đầu ra hoặc khung ảnh không còn |

## Trạng thái

Batch: `running`, `paused`, `needs_attention`, `completed`, `abandoned`. Ba trạng thái đầu giữ chỗ của project. Mỗi project chỉ có một batch giữ chỗ, do unique index bảo đảm.

Trang: `pending` → `dispatching` → `generating` → `succeeded`, `failed` hoặc `unknown`. Trang `pending` chuyển thành `cancelled` khi batch bị kết thúc.

- Khóa của yêu cầu ảnh, `batch:{batchId}:{pageId}:{attempt}`, được commit ở bước `dispatching`, trước khi gọi module images. Sau khi khởi động lại, coordinator gọi lại với đúng khóa đó và module images trả job đã có.
- Một trang lỗi làm batch `running` chuyển sang `needs_attention` và các trang `pending` dừng lại.
- `resume` chạy tiếp các trang `pending` và giữ nguyên trang lỗi. `retry_page` chỉ đưa trang lỗi về `pending`.
- Job ảnh có `provider_outcome_unknown` cho trang `unknown`. Batch không bao giờ đổi `unknown` thành `failed`, nên không có lần gọi thứ hai khi chưa rõ kết quả.
- `pause` và `abandon` không hủy yêu cầu ảnh đang chạy. Coordinator vẫn ghi kết quả của yêu cầu đó.

## Cấp phát và lưu ảnh

`POST generation-batches` chạy một transaction: khóa project, trả lại batch cũ nếu trùng key, kiểm tra capability, workspace, dàn ý và lineage, biên dịch prompt, kiểm tra chỗ của project, rồi tạo batch, các artifact đầu ra, khung ảnh và mapping trang. Không có job ảnh nào trước khi transaction commit.

Hai module dùng chung được tách thêm hàm nhận transaction của bên gọi:

- `artifacts.CreateTx` tạo artifact.
- `editing.Service.CommitTx` ghi document. Hàm này giữ nguyên thứ tự khóa, kiểm tra schema, quy tắc khóa và lịch sử phiên bản.

Mỗi artifact đầu ra có khung ảnh `page-image` phủ toàn canvas, ở revision 2.

Khi lưu ảnh, server lấy asset và khung ảnh từ mapping của batch. Ảnh đã nằm sẵn trong khung thì không tạo revision mới.

## Kiểm thử

| Ca trong ticket | Test |
| --- | --- |
| T01, T02, T09 | `TestIntegrationBatchGeneratesAndAppliesApprovedPages` |
| T03, T04, T05, T12 | `TestIntegrationBatchStartIsAtomicAndIdempotent` |
| T06, T07, T08 | `TestIntegrationBatchRecoversRetriesAndAbandons` |
| T10, T11 | `TestIntegrationBatchApplyConflictsAndOwnership` |
| T03 (compiler) | `TestBatchCompiler*` trong `batch_test.go` |
| T01, T04, T07–T12 (giao diện) | `GenerationBatchPanel.test.tsx` |
| Trình duyệt, fixture HTTP | `frontend/tests/generation/batch.spec.ts` |

Bốn test tích hợp đã được thêm vào `scripts/verification/required-db-tests.json`. Chúng dùng service và repository thật của module images với một adapter ảnh có kịch bản. Dàn ý đã duyệt trong các test là fixture, và con trỏ workspace được ghi trực tiếp thay cho transaction duyệt của S4-06.

```bash
cd backend && go test ./internal/planning/                       # không cần DB
node scripts/verification/database.mjs --provision --required    # PostgreSQL dùng một lần
cd frontend && npx vitest run src/features/generation/planning/batch
```

## Việc còn lại

- Nối `ApprovedOutlineSource` và `GET P/outlines/{id}` khi S4-06 merge, rồi chạy lại T01 trên luồng thật.
- Đối chiếu kiểu `GenerationBatch`, `BatchPage` và các mã lỗi với contract §4.
- Smoke test với nhà cung cấp thật trong S4-08.
- Migration `00008_generation_batches.sql` có thể trùng số với migration của S4-05/S4-06. Bên merge sau cần đổi số.
