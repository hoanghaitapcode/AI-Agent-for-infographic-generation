# Canvas adapter TV2 placeholder

`PlaceholderCanvas` là SVG + form sửa text tạm, thay thế qua prop `Canvas` của
EditorHost khi TV1 bàn giao. Props: spec immutable, readOnly, selectedId,
onSelect(elementId), onChange(nextSpec). Không mutate spec hoặc tự tăng revision.

Hiển thị text tiếng Việt, rectangle/ellipse/line theo thứ tự elements, frame,
rotation, opacity và style; ảnh luôn placeholder. Chọn layer bằng nút để thao tác
được bằng bàn phím. Sửa textarea chỉ thay text của element được chọn; content lock
và readOnly vô hiệu hóa chỉnh sửa. Không drag/resize/export; TV1 giữ quyền sở hữu
canvas chính thức. Props chỉ có dữ liệu/handler, không serialization Fabric.

EditorHost key theo projectId và dùng useDocumentPersistence. Parent phải guard
đổi project/sign-out nếu dirty; nút Về dự án hiện có xác nhận bỏ draft. Auth 401
không redirect. Shared fetch/CSRF thật có thể inject qua createDocumentAPI; transport
tạm nằm trong editor/api/authenticated-fetch.ts, không cấp identity hay token.

Routes: `/editor-demo` dùng fixture + localStorage/Web Locks; `/projects/[id]/edit`
dùng Go API qua same-origin với session thật khi TV1 nối xong. `/projects` hiện là
placeholder điều hướng, chưa list/create project. Demo không phải bằng chứng DB/auth.

Draft giữ trong memory; reload chỉ giữ nội dung đã save. Hai tab demo chung origin
có conflict khi cùng baseRevision. Web Locks yêu cầu browser có API này (Chrome
đang dùng để test). Không dùng dữ liệu demo làm project thật.
