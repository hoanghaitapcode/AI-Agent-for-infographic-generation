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

## Validation ngoài JSON Schema

Go validator còn phải kiểm tra:

- Element ID không trùng.
- Frame và nội dung phù hợp với canvas/quy tắc nghiệp vụ.
- Document ID khớp row đang cập nhật.
- Revision trong spec do server gán.
- Asset thuộc đúng project.
- Các thuộc tính bị khóa không thay đổi.

Fixture `fixtures/document-example.json` có text tiếng Việt, shape và image placeholder để frontend và seed dùng cùng một cấu trúc.
