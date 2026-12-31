# InfoCraft Design System · 1.0 RC1

Đây là CSS thuần và HTML mẫu. Không có dependency UI hay build step bắt buộc. Trang tra cứu ở index.html. Bản độc lập cần giữ fonts/, icons/, styles/, components.css, tokens.css và các đường dẫn tương đối. Các liên kết đến prototype cần cả bộ Team.

## Dùng trên trang mới

Sao chép thư mục design-system vào public/ hoặc vị trí tệp tĩnh của ứng dụng. Nhúng một lần ở layout gốc và đặt class ic trên phần tử bao. Nếu dùng Next.js, nạp stylesheet trong layout và đổi class thành className trong JSX. Không import style.css của prototype vào sản phẩm vì có selector toàn cục.

```html
<link rel="stylesheet" href="/design-system/components.css">
<main class="ic">
  <button type="button" class="ic-button">Tạo dự án</button>
</main>
```

| API | Cách dùng |
|---|---|
| .ic-button | Nút chính. Ghép .ic-secondary, .ic-ghost hoặc .ic-compact. Dùng disabled, aria-pressed hoặc aria-busy theo trạng thái. |
| .ic-field, .ic-input, .ic-error | Nhãn bao input/select. Liên kết lỗi bằng aria-describedby và đánh dấu aria-invalid. |
| .ic-switch | Label bao checkbox role=switch. Ứng dụng xử lý change. |
| .ic-row, .ic-bar | Căn hàng hành động hoặc header. Cho phép xuống dòng khi thiếu chỗ. |
| .ic-composer | Textarea và hàng công cụ. Ứng dụng kiểm tra nguồn, gắn xử lý submit, Cmd/Ctrl+Enter và lưu nháp. |
| .ic-choice | Nút chọn hình, aria-pressed. Khi chọn một mục, đặt các mục khác trong cùng nhóm thành false. |
| .ic-dialog, .ic-drawer | Dùng dialog.showModal(), form method=dialog. Đặt dialog bên trong .ic. Mỗi dialog có id riêng. |
| .ic-disclosure | details/summary cho thông số nâng cao. |

Ví dụ trong guide minh họa markup. Copy HTML không mang theo handler của guide.js. Xem example.html để tham khảo xử lý sự kiện không phụ thuộc thư viện. Với React, dùng state và ref thay cho handler HTML nội tuyến.

## Duy trì

- Nguồn token là tokens.css. Chỉnh ở đây, sau đó chạy `python3 export.py` trong thư mục này để cập nhật tokens.json và data.js. Windows có thể dùng `py -3 export.py`. JSON chứa giá trị CSS dạng chuỗi.
- SVG icon dùng currentColor. Khi nhúng inline, đặt width, height và aria-hidden. Nút chỉ có icon cần aria-label. mark.svg là logo tham chiếu của prototype.
- styles/ là ảnh mẫu phong cách, không phải icon điều hướng. fonts/ có Be Vietnam Pro 400/600 và Newsreader Italic cùng giấy phép OFL.
- Khi thay đổi hệ thống, test lại example.html, các trang dùng chung token và đối chiếu prototype. Ghi thay đổi vào pull request. Không coi toàn bộ bản demo đã đạt chuẩn accessibility nếu chưa kiểm thử.
