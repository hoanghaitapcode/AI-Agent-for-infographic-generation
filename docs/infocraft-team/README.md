# InfoCraft · Bộ bàn giao cho team

**1.0 RC1** là bản để đối chiếu và thử nghiệm nội bộ. Ba màn hình đã được duyệt về hướng UX. Màu, font, logo và API component vẫn có thể được tinh chỉnh trước khi tích hợp.

## Lấy mã từ GitHub

Nếu dùng Git, clone nhánh riêng vào một thư mục trống. Nếu đã có ZIP, bỏ qua bước này.

```sh
git clone --single-branch --branch codex/infocraft-design-system https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation.git infocraft-review
cd infocraft-review/docs/infocraft-team
```

## Chạy tại máy

1. Giải nén toàn bộ. Mở Terminal ở thư mục này.
2. Windows chạy `py -3 run.py`. macOS/Linux chạy `python3 run.py`. Cần Python 3.9+ và Chrome hoặc Edge mới. Không cần npm, API key hay máy chủ ứng dụng.
3. Mở URL được in ra nếu trình duyệt chưa tự mở. Chọn **Chạy prototype** hoặc **Design System**. Nhấn Ctrl+C trong Terminal để dừng. Nếu 48142 bận, script tự chọn cổng khác.

Giữ nguyên cấu trúc thư mục. Không dùng file:// để test. Chia sẻ ZIP cho đồng đội, vì URL 127.0.0.1 chỉ hoạt động trên máy đang chạy script.

## Đọc theo vai trò

- **Test sản phẩm** · Xem [hướng dẫn prototype](prototype/README.md) và [kịch bản nghiệm thu](docs/QA.md).
- **Thiết kế** · Mở Design System, đọc [nguyên tắc và bảng đối chiếu](docs/DESIGN_SYSTEM.md).
- **Lập trình** · Đọc [API CSS](design-system/README.md), sao chép phần cần dùng và mở [trang mẫu](design-system/example.html) qua localhost.
- **Dùng AI hỗ trợ** · [AGENTS.md](AGENTS.md) nêu phạm vi, nguồn tham chiếu và tiêu chí review. Tệp này không tự áp dụng sang repo khác.

Thư mục bàn giao chỉ chứa prototype, Design System và tài liệu. Khi clone cả repository, chỉ cần chạy trong docs/infocraft-team. Prototype là bản tham chiếu riêng. Thay đổi CSS của Design System chưa tự động thay đổi ba màn mẫu.
