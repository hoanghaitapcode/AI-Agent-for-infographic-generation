# Manual test E2E toàn bộ web InfoCraft

Kịch bản này dành cho bản `main` và kiểm tra luồng chính từ đăng nhập đến tạo, chỉnh sửa, lưu và xuất infographic. Dùng PostgreSQL test riêng cùng các provider mock để tránh gọi dịch vụ AI thật. Thời gian dự kiến: 30–45 phút.

## Phạm vi

- Đăng ký/đăng nhập, tạo project và artifact.
- Lập kế hoạch nội dung bài viết, phân tích có dẫn chứng và chọn hướng trình bày (nếu bật Article Planning).
- Tạo ảnh mock, áp dụng ảnh vào artifact, chỉnh sửa và lưu.
- Mở lịch sử phiên bản, xem trước, khôi phục và xuất PNG.
- Kiểm tra tải lại trang, quyền truy cập, ngôn ngữ, theme và màn hình hẹp.

## Chuẩn bị môi trường

1. Checkout `main` mới nhất, cài Node.js/npm và Go theo phiên bản project; cài Goose `v3.27.3`.
2. Dùng một PostgreSQL **test riêng**, không dùng database production hoặc database có dữ liệu cần giữ. Nếu cần, tạo hai role `anon` và `authenticated` (`NOLOGIN`) trên cluster test; Supabase đã có sẵn.
3. Từ PowerShell tại `D:\DATN\backend`, điền URL test vào biến môi trường và chạy migration. Không ghi URL thật vào tài liệu, log hoặc commit.

```powershell
$env:DATABASE_URL = '<URL PostgreSQL test riêng; sslmode=require nếu dùng Supabase>'
$env:MIGRATION_DATABASE_URL = $env:DATABASE_URL
goose -dir db/migrations postgres "$env:MIGRATION_DATABASE_URL" up

$env:APP_ENV = 'development'
$env:API_ADDR = '127.0.0.1:18080'
$env:DEV_MODE = 'true'
$env:ALLOW_DB_FALLBACK = 'false'
$env:USE_MOCK_IMAGE_ADAPTER = 'true'
$env:ENABLE_ARTICLE_PLANNING = 'true'
$env:INFOCRAFT_PLANNING_TEXT_PROVIDER = 'mock'
$env:INFOCRAFT_TEXT_PROVIDER = 'mock'
go run ./cmd/api
```

4. Mở terminal thứ hai tại `D:\DATN\frontend`:

```powershell
npm ci
Remove-Item Env:NEXT_PUBLIC_API_URL -ErrorAction SilentlyContinue
$env:API_INTERNAL_URL = 'http://127.0.0.1:18080'
npm run dev
```

5. Mở `http://localhost:3000/api/readyz`. Chỉ bắt đầu test khi endpoint báo database đã kết nối. Nếu backend không khởi động vì hết kết nối DB, kiểm tra/cấu hình một DB test có connection pool riêng; không bật fallback để coi server chưa sẵn sàng là thành công.
6. Mở `http://localhost:3000`. Tạo tài khoản test mới. Các project, tài khoản và ảnh test được lưu trong DB test.

> Mock giúp kiểm tra luồng giao diện và lưu trữ; ảnh mock không đánh giá chất lượng sinh ảnh thật. Nếu tab phân tích không xuất hiện, kiểm tra cấu hình planning ở backend và tải lại artifact.

## Luồng kiểm thử

Ghi Pass/Fail và kết quả thực tế từng bước. Dừng và ghi lại lỗi nếu một bước chặn các bước sau.

| # | Thao tác trên web | Kết quả mong đợi | Pass/Fail |
|---|---|---|---|
| 1 | Đăng ký tài khoản mới, đăng xuất, đăng nhập lại. Thử nhập sai mật khẩu một lần. | Đăng ký/đăng nhập thành công; sai mật khẩu hiện thông báo dễ hiểu, không làm mất dữ liệu form nhạy cảm. Sau đăng nhập mở được trang project. | |
| 2 | Tạo project `E2E - Infographic`, mở project và tạo artifact `Phân loại rác`. | Project và artifact xuất hiện trong workspace; tên hiển thị đúng sau khi tải lại trang. | |
| 3 | Mở tab **Phân tích bài viết**. Nhập nội dung bên dưới, lưu bài viết và lưu yêu cầu nội dung: mục đích **Tóm tắt**, đối tượng **Người dân khu phố**, độ chi tiết **Thông thường**, ý cần giữ gồm `120` và `999999`. | Nguồn và yêu cầu báo đã lưu; thao tác phân tích khả dụng. | |
| 4 | Bấm **Phân tích nội dung**, đợi xong. Mở đoạn dẫn chứng của ý có `120`, sau đó bấm **Dùng bản phân tích**. | Có thông điệp chính và các ý; kết quả nhận diện là mock. `999999` được báo là thiếu căn cứ, không được biến thành dữ kiện. Đoạn dẫn chứng trích đúng nguồn. Sau khi dùng, tải lại vẫn thấy phân tích đã chọn. | |
| 5 | Xem gợi ý cách trình bày, mở phần căn cứ và các định dạng khác; chọn **Thống kê** hoặc **Danh sách**, lưu, rồi tải lại. | Gợi ý có lý do/căn cứ; lựa chọn chỉ đổi sau khi lưu; reload giữ đúng hướng đã lưu. Nếu artifact có nội dung dàn ý, xác nhận ảnh hưởng trước khi thay hướng. | |
| 6 | Mở tab **Tạo ảnh**. Nhập prompt `Infographic tiếng Việt về phân loại rác tại khu phố, bố cục rõ ràng, màu xanh lá và kem`, bấm nút tạo ảnh. Chờ job kết thúc rồi áp dụng ảnh vào artifact. | Giao diện báo đang tạo rồi hiển thị ảnh kết quả mock; có thể áp dụng ảnh vào canvas/artifact. Không cần API key AI thật. | |
| 7 | Mở tab **Chỉnh sửa**. Chọn một đối tượng văn bản hoặc hình, thay đổi nội dung/vị trí/kích thước nếu công cụ hỗ trợ, rồi lưu. Rời artifact và mở lại. | Canvas nhận thao tác; trạng thái lưu hoàn tất; thay đổi còn nguyên khi mở lại. Khi có thay đổi chưa lưu, điều hướng cảnh báo và cho ở lại hoặc xác nhận rời trang. | |
| 8 | Mở lịch sử phiên bản trong workspace/chỉnh sửa. Chọn một phiên bản cũ để xem trước; xuất PNG của phiên bản hiện tại. Sau đó khôi phục phiên bản cũ nếu có ít nhất hai phiên bản. | Danh sách phiên bản thuộc đúng artifact; preview khớp phiên bản đã chọn; tải được file PNG mở được. Khôi phục yêu cầu xác nhận và tạo trạng thái/phiên bản mới có thể kiểm tra lại. | |
| 9 | Tải lại trang artifact, sau đó mở cùng artifact ở tab trình duyệt thứ hai. Ở tab thứ nhất lưu một chỉnh sửa; thử lưu chỉnh sửa khác từ tab thứ hai với dữ liệu cũ. | Dữ liệu đã lưu không mất sau reload. Tab cũ nhận biết xung đột/thay đổi phía máy chủ hoặc yêu cầu tải bản đã lưu; không âm thầm ghi đè phiên bản mới. | |
| 10 | Đăng xuất; đăng nhập bằng tài khoản test thứ hai và mở URL project/artifact đã ghi từ tài khoản thứ nhất. | Tài khoản thứ hai không thể đọc hoặc sửa project/artifact của tài khoản thứ nhất; được chuyển về đăng nhập hoặc nhận lỗi không có quyền. | |
| 11 | Đăng nhập lại tài khoản đầu. Đổi VI/EN, sáng/tối; thử màn hình desktop và viewport khoảng 390×844. Dùng Tab/Enter/Space để mở và chọn các thao tác chính. | Ngôn ngữ/theme được áp dụng; nội dung bài viết không bị dịch; không tràn ngang; focus nhìn rõ; các nút và hộp thoại dùng được bằng bàn phím. | |

### Nội dung bài viết mẫu

```text
📌 Các hộ phân loại rác tại nhà.
Năm 2025, có 120 hộ tham gia.
Phường mở 3 điểm thu gom.
```

Chữ `á` trong dòng đầu được tạo từ `a` và dấu sắc tổ hợp. Nội dung này giúp kiểm tra vùng trích dẫn Unicode.

## Kết quả nghiệm thu

Đạt khi tất cả bước phù hợp với cấu hình đều Pass. Nếu Article Planning không được bật trong môi trường nghiệm thu, ghi rõ cấu hình và đánh dấu các bước 3–5 là **Blocked**, không tính là Pass. Nếu chưa có hai revision, ghi bước khôi phục là **N/A** và tiếp tục các phần còn lại.

```text
Branch/commit main:
Ngày, người test:
Trình duyệt/OS và viewport:
Database test và backend readiness:
Image provider: mock / real
Planning provider: mock / real / disabled
Kết quả: __ Pass / __ Fail / __ Blocked / __ N/A
Các bước Fail/Blocked + cách tái hiện:
Kết quả thực tế và kỳ vọng:
Ảnh chụp / request ID / lỗi console:
```

Không đưa mật khẩu, connection string hoặc API key vào phần ghi nhận.


## So sánh Canvas với HTML/CSS trong Studio

Trong một thiết kế thử, chọn **Tạo nội dung → Sinh nền và chèn chữ**. Kiểm tra trên Chrome trước. Bản xem trước và ảnh tải xuống dùng chung một PNG 1080 × 1350. Cả hai cách dựng dùng cùng ảnh nền, nội dung, khung chữ và thứ tự lớp. Canvas đo chữ theo quy tắc của trình chỉnh sửa. HTML/CSS dùng cách ngắt dòng của trình duyệt và cân bằng dòng tiêu đề. HTML được dựng từ các lớp dữ liệu, không nhận mã HTML hay CSS do AI viết.

1. Mở **Góc vườn ban mai**. Xuất PNG, chuyển từ **Canvas** sang **HTML/CSS** và xuất lần nữa. So vùng cắt ảnh, khoảng cách chữ và chỗ ngắt dòng ở tiêu đề. Hai lần xuất phải giữ đúng dấu, kể cả khi chọn một khung chữ. Phần chọn khung chỉ hiện khi chỉnh sửa.
2. Thử **Giấy cũ thành giấy mới** (trình tự) và **Hai cách pha cà phê** (so sánh). Ba mẫu chữ dùng chung nền vườn để kiểm tra bố cục miễn phí. Chọn nền từ lịch sử ảnh hoặc tạo nền mới nếu muốn đánh giá độ phù hợp của minh họa.
3. Thử nhập từng mục, hoặc dán nguồn công khai rồi nhấn **Chia nội dung bằng Gemini**. Bước này dùng `GEMINI_API_KEY` của backend. Kiểm tra 2–4 mục, số liệu và phong cách trước khi tạo ảnh. Nếu phản hồi lỗi, các mục đang chỉnh sửa phải còn nguyên.
4. **Tạo nền không chữ** gửi tiêu đề, các mục, phong cách và vùng dành cho hình/chữ qua job tạo ảnh hiện có. GPTi2 dùng khổ 768 × 1024, các nhà cung cấp khác dùng mặc định. Nguồn phí theo lựa chọn của Studio. Khi dùng mock chỉ có ảnh giữ chỗ. Khi dùng dịch vụ thật chỉ tạo một lần rồi đổi bộ dựng để so sánh trên cùng ảnh. Kiểm tra riêng việc ảnh có chữ thừa hoặc lấn vào chú thích cuối trang.
5. Chọn một tiêu đề, sửa nội dung, cỡ, màu, căn lề và phông toàn trang. Kéo khung hoặc dùng mũi tên, giữ Shift để đổi kích thước. Chữ tràn phải chặn lưu và xuất. **Dàn lại khung** tính lại kích thước theo nội dung và đặt lại định dạng.
6. **Lưu vào thiết kế → Lưu phiên bản** thay bố cục hiện tại bằng nền và các lớp chữ trong một revision mới. Khi lưu nền mẫu, Studio tải ảnh mẫu vào kho tài sản của dự án. Tải lại, kiểm tra cả **Lớp chữ** lẫn hai bộ dựng. Nội dung nguồn và lựa chọn bộ dựng không thuộc tài liệu đã lưu. Thử lưu từ tab cũ và kiểm tra bản nháp không bị mất khi gặp lỗi xung đột.

Chạy kiểm thử tự động từ `frontend` khi Next đang chạy. Các yêu cầu API trong Playwright dùng fixture.

```sh
npm test -- src/features/generation/poster
npx playwright test --config tests/generation/playwright.config.mts -g 'poster:'
```
