# Document editing contract v1

`document-spec.schema.json` là contract nguồn cho canvas, seed và Document API. Thay đổi không tương thích phải tăng `schemaVersion` và có kế hoạch chuyển dữ liệu.

## Quyền sở hữu dữ liệu

- Server cấp `documentId` và `revision`; client không được đổi hai giá trị này khi lưu.
- `elements[].id` ổn định trong suốt vòng đời phần tử và phải duy nhất trong document. JSON Schema kiểm tra định dạng ID; Go validator kiểm tra tính duy nhất.
- `image.assetId` có thể là `null` trong draft. Khi có giá trị, asset phải tồn tại và thuộc cùng project.
- Mỗi project có đúng một document trong MVP.

## Lưu document

Request lưu gửi `baseRevision` riêng với `spec`. Server kiểm tra `baseRevision` với revision hiện tại trong cùng transaction.

Nếu khớp, server tăng revision đúng 1, ghi revision mới vào `spec`, cập nhật document và insert snapshot. Nếu không khớp, server trả `409 Conflict` cùng revision hiện tại; client giữ draft và để người dùng quyết định tải bản mới.

## Locks

| Lock | Thao tác bị chặn |
|---|---|
| `position` | Thay đổi `frame.x`, `frame.y` hoặc `frame.rotation` |
| `size` | Thay đổi `frame.width` hoặc `frame.height` |
| `content` | Thay đổi text, style nội dung, shape type hoặc asset của image |

Go service phải so sánh document cũ và mới để thực thi locks. UI disable thao tác bị khóa để phản hồi sớm, nhưng kiểm tra phía server vẫn là nguồn quyết định.

Server áp dụng locks của **bản đã lưu**: mở khóa và sửa giá trị đang khóa phải
thành hai lần lưu riêng. Bất kỳ lock nào cũng chặn xóa element, đổi kind,
đổi vị trí của element trong mảng layers và thay canvas. `content` còn bảo vệ
opacity, role, fit, altText và theme (font mặc định/màu chung). Rotation bỏ trống
tương đương 0, opacity bỏ trống tương đương 1. Tuần 1 chưa có UI bật/tắt khóa.

## Validation ngoài JSON Schema

Go validator còn phải kiểm tra:

- Element ID không trùng.
- Frame và nội dung phù hợp với canvas/quy tắc nghiệp vụ.
- Document ID khớp row đang cập nhật.
- Revision trong spec do server gán.
- Asset thuộc đúng project.
- Các thuộc tính bị khóa không thay đổi.

Fixture `fixtures/document-example.json` có text tiếng Việt, shape và image placeholder để frontend và seed dùng cùng một cấu trúc.

## HTTP và transaction đã triển khai

GET `/api/v1/projects/{id}/document` trả DocumentSpec hiện tại.
PUT cùng đường dẫn nhận `{"baseRevision":1,"spec":DocumentSpec}` và trả spec
đã lưu với revision mới sau khi commit. `spec.revision` phải bằng `baseRevision`.
Request tối đa 1 MiB; tối đa 500 elements theo schema. Revision là số nguyên
dương tối đa 2147483647. Element có thể nằm ngoài canvas để hỗ trợ kéo/cắt;
frame width/height phải dương, các giá trị số phải hữu hạn.

Luồng ghi: validate JSON Schema → begin → khóa project có đúng owner → khóa
document → kiểm tra revision/ID/locks → kiểm tra tất cả asset trong một query
và giữ key-share lock → update document → insert snapshot → touch project → commit.
Timestamps cập nhật dùng thời điểm statement để không lấy thời điểm transaction
bắt đầu trước khi chờ khóa. Mọi lỗi trước commit đều rollback.

Lỗi bổ sung so với [Project API](project-api.md):

- 422 `invalid_document`: schema, ID/revision, ID element trùng, asset hoặc locks sai.
- 409 `revision_conflict`: có `error.currentRevision`; client giữ draft, không tự retry.

Ví dụ conflict:

```json
{"error":{"code":"revision_conflict","message":"Document has changed in another session.","currentRevision":2}}
```

Schema được nhúng vào binary từ `backend/internal/editing/document-spec.schema.json`.
Đây là bản runtime của schema trong docs; test bắt buộc hai bản giống nhau và
fixture hợp lệ. Validator dùng [jsonschema v6](https://github.com/santhosh-tekuri/jsonschema)
với `AssertFormat` để kiểm tra UUID.

`editing.Service.Save` là đường ghi document dùng chung; TV3/TV4 không cập nhật
JSONB riêng khi gắn ảnh hoặc restore. Kiểm tra key-share chỉ bảo vệ asset trong
transaction này; TV3 còn phải ngăn xóa/ghi đè bytes đang được snapshot tham chiếu.

Kiểm chứng 2026-09-19: unit tests schema/locks, `go vet`, `sqlc vet` và integration
test Supabase pass cho save, hai PUT cạnh tranh, snapshot bất biến, rollback khi
INSERT snapshot lỗi, owner/asset isolation và đọc lại qua handler mới.
