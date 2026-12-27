# P0 · Đối chứng trên fbb29a1

Bảy lượt Gemini 3.1 Flash Lite, mỗi đề đúng một yêu cầu. Bản đầu tiên giữ nguyên để đánh giá. Chín prompt của bài SC08 khớp bản lưu. Dùng một thang điểm cho cả hai mốc. [Tiêu chí](rubric.json) · [Đề bài](cases.json).

| Ca | Top 1 | Vấn đề cần theo dõi ở B |
|---|---|---|
| C01 | Bento Grid | Có nhiệm vụ, kỹ năng, công cụ và lộ trình. Thiếu môi trường làm việc. |
| C02 | Bento Grid | Đề ngành học bị chuyển thành định hướng nghề lập trình. Cần chương trình học và đầu ra đa dạng. |
| C03 | Bento Grid | Hai danh sách và bảng tóm tắt chưa đối chiếu cùng trục. |
| C04 | Linear Progression | Gọi mã nguồn là sản phẩm thực thi. Đánh dấu sai kỹ thuật và dừng trước khi trả phí. Không thay ảnh A bằng ảnh cũ. |
| C05 | Linear Progression | Ý định tuần hoàn bị phân loại sequence. |
| C06 | Linear Progression | Ba khối gồm thành phần, luồng và dịch vụ hỗ trợ bị xếp như ba giai đoạn. |
| C07 | Linear Progression | Cần kiểm tra mốc tháng. Đừng coi hoàn tất sáu tháng là đảm bảo nghề nghiệp. |

Chi phí thực và điểm ảnh ghi riêng theo biên lai và báo cáo cuối ở output/quality. Guard đồng thời ở API có phạm vi một process. Phiên bản DB bảo vệ ghi đè giữa các instance nhưng chưa loại bỏ hai yêu cầu model đồng thời ở hai instance.
