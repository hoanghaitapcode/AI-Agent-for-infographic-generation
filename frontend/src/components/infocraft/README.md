# InfoCraft React UI

Bộ component dùng chung cho React 19, TypeScript và Next App Router trong đồ án. Dùng cho trang mới theo [Design System](../../../../docs/infocraft-team/docs/DESIGN_SYSTEM.md). Các trang hiện tại vẫn dùng bộ UI đã có.

## Chạy thử

Từ thư mục frontend trên nhánh `codex/infocraft-design-system`, dùng Node 22.12+ hoặc 24 LTS và chạy

```sh
npm ci
npm run ui:preview
```

Mở [thư viện tương tác](http://127.0.0.1:48143/). [Mã ví dụ](../../../ui-preview/main.tsx) minh họa cách nối state, nguồn đính kèm và phiên bản. Demo dùng dữ liệu cục bộ, chỉ đọc tên tệp. Mẫu minh họa phong cách không phải ảnh do AI tạo. Chạy demo không cần backend.

## Ví dụ trang mới

Import qua `@/components/infocraft` để nạp CSS và font. Bọc vùng cần áp dụng trong một `InfoCraftUI`. Đặt các callback trong Client Component.

```tsx
"use client";

import { useState } from "react";
import { InfoCraftUI, Input, Button } from "@/components/infocraft";

export default function ProjectForm() {
  const [name, setName] = useState("");
  const [saved, setSaved] = useState("");
  return (
    <InfoCraftUI>
      <form onSubmit={e => { e.preventDefault(); setSaved(name.trim()); }}>
        <Input label="Tên dự án" required value={name}
          onChange={e => setName(e.target.value)} />
        <Button type="submit" disabled={!name.trim()}>Lưu tên</Button>
        <output>{saved}</output>
      </form>
    </InfoCraftUI>
  );
}
```

## Tra cứu

| Thành phần | Cách dùng |
| --- | --- |
| InfoCraftUI | Bọc trang hoặc khu vực cần kiểu chữ và CSS InfoCraft. |
| Button, IconButton | variant nhận primary, secondary hoặc ghost. compact thu gọn, loading khóa thao tác. Mặc định type là button. IconButton cần label. |
| Input, Textarea, Select | Truyền label và thuộc tính HTML. error thay hint và liên kết lỗi với trường. Select nhận các option qua children. |
| Switch, Disclosure | Dùng checked và onChange cho switch. Disclosure nhận summary và nội dung mở rộng. |
| FileUploader | onFiles nhận File[]. Trang xử lý giới hạn tệp, tải lên và thông báo lỗi. |
| Modal, Drawer | Truyền title và một trigger nhận ref hoặc tự điều khiển qua open và onOpenChange. Escape đóng hộp thoại. |
| Tooltip | Truyền text và một nút có thể nhận focus. Dùng label riêng cho nút biểu tượng. |
| Header, Sidebar | brand và stage điều chỉnh header theo input, proposal hoặc workspace. Sidebar cần heading. |
| ContentComposer | Truyền value, onValueChange, keep, onKeepChange, onSubmit. Khởi tạo keep bằng false. Component tự tạo form. |
| ChoiceGroup, LayoutPicker, StylePicker, VersionPanel | Truyền options gồm id, label, preview tùy chọn và disabled tùy chọn. value là id đang chọn. onValueChange nhận id mới. ChoiceGroup cần label. |
| ProposalLayout | Truyền content, preview và design. Từ 1024 px hiển thị ba cột. 761–1023 px có hai cột và nút xem trước. Từ 760 px trở xuống xếp dọc. Giữ state bên ngoài preview. |
| AIEditPanel | Truyền value, onValueChange, onApply và loading. Trang quyết định quyền sửa theo lớp và gọi API. |

## Quy ước tích hợp

- ContentComposer nhận attachments và webAction. Enter xuống dòng, Ctrl hoặc ⌘ + Enter gửi khi hợp lệ. Khi keep bật, webAction ẩn và mọi nguồn ready đều cần confirmed. Nối onReview với thao tác xác nhận đoạn, onRemove với thao tác bỏ nguồn. Nguồn pending hoặc error chặn gửi.
- Ở màn đề xuất, chỉnh nội dung bên trái. Preview chỉ hiển thị và có thể đưa focus về trường liên quan. Khi tạo ảnh, trang khóa các điều khiển và giữ bản nháp khi hủy.
- Ở màn thành phẩm, không chuyển phương thức tạo ảnh của phiên bản hiện tại. Trang quản lý lớp, lịch sử, lưu trữ và API. Component không thực hiện yêu cầu mạng.
- Dùng token --ic-* trong extensions.css. Khi thay đổi CSS hoặc font gốc trong docs/infocraft-team/design-system, chạy `npm run ui:sync` từ frontend và commit cả theme kèm giấy phép. Không chỉnh tay theme. Việc đóng gói này cho phép build riêng thư mục frontend.
- Trước khi gửi thay đổi chạy `npm test -- src/components/infocraft`, `npm run typecheck` và `npm run lint`. Kiểm tra bàn phím và các mốc 760, 1024 px trong demo.
