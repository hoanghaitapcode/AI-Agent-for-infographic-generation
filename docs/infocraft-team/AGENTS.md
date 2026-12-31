# Hướng dẫn cho công cụ hỗ trợ lập trình

Đọc README.md, docs/DESIGN_SYSTEM.md và design-system/README.md. Xác định màn tham chiếu gần nhất và xem HTML/CSS/JS trước khi thay đổi.
- Giữ nguyên các quyết định về luồng, vai trò từng màn và hai chế độ tạo ảnh.
- Khi làm trang mới, tái sử dụng biến --ic- và component .ic-. Tránh import CSS toàn cục của prototype. Giữ các giá trị màu của tác phẩm tách biệt với UI.
- Không tự thêm dependency hoặc đổi kiến trúc chỉ để dùng bộ CSS này. Khi mở rộng token, cập nhật tệp xuất bằng design-system/export.py.
- Không chuyển app mô phỏng thành nguồn dữ liệu sản phẩm. Nếu chưa có dịch vụ thật, ghi rõ giới hạn và không hiển thị kết quả giả như tác vụ đã thành công.
- Kiểm tra docs/QA.md, các trạng thái rỗng, bận, lỗi và focus. Báo rõ điều đã kiểm tra và phần chưa kiểm tra.
