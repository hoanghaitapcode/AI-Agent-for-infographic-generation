# ĐỀ XUẤT ĐỒ ÁN TỐT NGHIỆP

## 1. Thông tin chung

**Tên đề tài đề xuất:** Nghiên cứu và xây dựng nền tảng tạo sinh infographic từ nội dung văn bản dưới hai hình thức: ứng dụng SaaS và bộ công cụ MCP/CLI + Skill.

**Tên tiếng Anh:** Research and Development of an Infographic Generation Platform with a SaaS Application and an MCP/CLI Skill Toolkit.

**Mục tiêu sản phẩm:** Giúp người dùng chuyển một bài viết hoặc nội dung truyền thông thành một hoặc nhiều infographic có bố cục hấp dẫn, chữ và số liệu chính xác, có thể xem trước, chỉnh sửa và xuất bản.

**Hai sản phẩm cần bàn giao:**

1. **SaaS:** Ứng dụng web có giao diện từ nhập nội dung đến xuất infographic hoàn chỉnh. Hệ thống chủ động gọi các API LLM và sinh ảnh bằng cấu hình của dịch vụ.
2. **MCP/CLI + Skill:** Bộ công cụ chạy độc lập để người dùng sử dụng trong một AI host tương thích. Host dùng mô hình ngôn ngữ mà người dùng có quyền truy cập để điều phối; MCP/CLI thực hiện các thao tác xác định như kiểm tra dữ liệu, bố cục, dựng ảnh và xuất file.

Hai sản phẩm có cách cài đặt và vận hành riêng, nhưng tái sử dụng cùng định dạng tài liệu, bộ template, thuật toán layout, bộ kiểm tra và renderer. Đây là đề xuất kiến trúc nhằm tránh kết quả giữa hai sản phẩm khác nhau.

## 2. Bối cảnh và bài toán

Người dùng thường có sẵn bài viết, thông báo, tài liệu phổ biến kiến thức hoặc dữ liệu thống kê nhưng thiếu thời gian và kỹ năng thiết kế để chuyển thành infographic. Việc chỉ yêu cầu một mô hình sinh ảnh tạo infographic có thể cho kết quả nhanh, song dễ gặp lỗi chữ, sai số liệu, bố cục chưa phù hợp với mục tiêu truyền thông và khó sửa từng chi tiết.

Đề tài giải quyết chuỗi công việc đầy đủ: **hiểu nội dung → chọn thông điệp → chọn hình thức trình bày → tạo phương án → xem trước → chỉnh sửa → kiểm tra → xuất bản**. Trọng tâm nghiên cứu là phối hợp LLM, model sinh ảnh và các thuật toán xác định để nâng chất lượng đầu ra, đặc biệt khi model sinh ảnh thể hiện chữ chưa tốt.

Sản phẩm hướng đến người tạo nội dung, giáo viên, sinh viên, nhóm truyền thông và người cần phổ biến thông tin bằng tiếng Việt. Phiên bản đầu tập trung vào infographic tĩnh; không đặt mục tiêu thay thế toàn bộ phần mềm thiết kế chuyên nghiệp.

## 3. Mục tiêu và câu hỏi nghiên cứu

### 3.1. Mục tiêu cụ thể

- Tạo được infographic từ nội dung tiếng Việt theo nhiều dạng: quy trình, so sánh, danh sách và thống kê cơ bản.
- Đưa ra ít nhất hai phương án nội dung hoặc thiết kế để người dùng lựa chọn.
- Cho phép duyệt dàn ý trước khi tạo bản thiết kế, sửa từng thành phần và tạo lại riêng phần cần thay đổi.
- Bảo đảm chữ quan trọng và biểu đồ được dựng bằng cơ chế có thể kiểm tra thay vì phụ thuộc hoàn toàn vào model sinh ảnh.
- Cung cấp cùng quy trình tạo infographic qua giao diện SaaS và qua MCP/CLI + Skill.
- Thử nghiệm, so sánh một số phương pháp tạo infographic trên model sinh ảnh có chất lượng chữ hạn chế.

### 3.2. Câu hỏi nghiên cứu

1. Phương pháp nào tạo infographic cân bằng tốt nhất giữa thẩm mỹ, độ đúng chữ/số liệu, khả năng chỉnh sửa, thời gian và chi phí?
2. Việc dùng Skill cùng các tool xác định có giúp AI host tạo infographic đa dạng, hấp dẫn hơn so với yêu cầu tạo infographic trực tiếp hay không?
3. Một định dạng tài liệu và renderer dùng chung có thể cho kết quả nhất quán giữa SaaS và MCP/CLI đến mức nào?

## 4. Phạm vi và quy trình sử dụng

### 4.1. Đầu vào

- Bài viết hoặc văn bản do người dùng dán vào hay tải lên dạng `.txt`/`.md`.
- Mục đích: tóm tắt, giáo dục, tuyên truyền hoặc quảng bá.
- Đối tượng đọc, giọng điệu, ngôn ngữ, kênh đăng và tỷ lệ hình mong muốn.
- Dữ liệu có cấu trúc và ảnh tham khảo là đầu vào mở rộng.

### 4.2. Đầu ra

- Một infographic hoặc một bộ infographic nhiều trang/ảnh.
- File PNG; PDF và SVG là các định dạng mở rộng.
- Tệp dự án có cấu trúc để mở lại và chỉnh sửa.
- Metadata: nguồn nội dung, phiên bản template, thông tin asset sinh ra và các cảnh báo chất lượng.

### 4.3. Luồng chính

1. Nhập nội dung và mục tiêu truyền thông.
2. Hệ thống trích xuất ý chính, con số, nguồn và đề xuất cách chia nội dung.
3. Người dùng duyệt hoặc sửa dàn ý.
4. Hệ thống gợi ý loại infographic, tỷ lệ, template và phong cách.
5. Tạo nhiều bản nháp hoặc biến thể để xem trước.
6. Người dùng chọn một bản, sửa trên editor hoặc ra lệnh bằng ngôn ngữ tự nhiên.
7. Hệ thống kiểm tra lỗi chữ, số liệu, khả năng đọc và bố cục.
8. Người dùng xuất bản cuối cùng.

## 5. Chức năng của ứng dụng SaaS

| Nhóm chức năng | Nội dung | Tech stack đề xuất |
|---|---|---|
| Tài khoản và dự án | Đăng nhập, tạo dự án, lưu nháp, mở lại, sao chép, xóa | Next.js, Fastify, PostgreSQL |
| Nhập nội dung | Dán bài viết, nhập brief, tải `.txt`/`.md`, đặt mục tiêu và độc giả | Next.js, React Hook Form, Zod |
| Phân tích nội dung | Tóm tắt, trích ý chính, số liệu, nguồn, phát hiện điểm thiếu/mâu thuẫn | LLM API adapter, JSON Schema/Zod |
| Duyệt dàn ý | Sửa tiêu đề, rút gọn ý, sắp xếp khối, xác nhận số liệu | React, Fastify, PostgreSQL |
| Gợi ý thiết kế | Đề xuất loại infographic, số ảnh, template, màu, font và tỷ lệ | LLM API + rule engine TypeScript |
| Tạo phương án | Tạo nhiều draft nội dung/bố cục/style; xem thumbnail và chọn | Template engine TypeScript, SVG renderer |
| Sinh hình minh họa | Sinh nền, illustration, sticker; lưu và tái sử dụng asset | Image API adapter, Sharp, S3-compatible storage |
| Editor | Sửa chữ, màu, ảnh, biểu đồ, vị trí, kích thước và thứ tự layer | React, SVG canvas, Zustand |
| Chỉnh sửa bằng câu lệnh | Chuyển yêu cầu thành thao tác có cấu trúc; preview trước khi áp dụng | LLM API, operation schema, Zod |
| Quản lý dữ liệu | Sửa bảng dữ liệu, vẽ chart và đồng bộ nhãn/số liệu | TypeScript, D3 scales, SVG |
| Chất lượng | Kiểm tra tràn chữ, tương phản, chồng lấn, số liệu và nguồn | TypeScript validators, SVG layout metrics |
| Phiên bản | Undo/redo, lưu revision, so sánh và khôi phục | PostgreSQL, document snapshots |
| Export | PNG và tệp dự án; PDF/SVG khi mở rộng | SVG renderer, resvg-js, Playwright cho PDF |
| Job và tiến độ | Xử lý sinh ảnh bất đồng bộ, retry, hiển thị trạng thái | BullMQ, Redis, Fastify |

**Giao diện chính:** trang dự án, trình tạo theo từng bước, màn hình so sánh phương án, editor với bảng layer/thuộc tính và trang lịch sử phiên bản. Với bản nhiều infographic, hệ thống có thêm thanh thumbnail để chuyển giữa các ảnh trong cùng bộ.

## 6. Chức năng của MCP/CLI + Skill

Sản phẩm này có thể cài và chạy mà không cần tài khoản SaaS. Dữ liệu dự án được lưu trong thư mục local hoặc vị trí do người dùng chỉ định. AI host giữ vai trò lập kế hoạch và gọi tool; kết quả là các file thật có thể xem và sửa tiếp.

| Thành phần | Chức năng | Tech stack đề xuất |
|---|---|---|
| CLI | `init`, `analyze`, `plan`, `generate`, `render`, `validate`, `export` | Node.js, TypeScript, Commander |
| MCP server | Cung cấp tool tạo tài liệu, chọn template, áp dụng chỉnh sửa, render và export | MCP TypeScript SDK, Zod, stdio |
| Skill | Hướng dẫn AI host hỏi brief, phân tích nội dung, chọn phương pháp, tạo biến thể, tự đánh giá và sửa | `SKILL.md`, ví dụ và checklist |
| Project local | Lưu `ContentSpec`, `DocumentSpec`, asset, preview và manifest | JSON, filesystem, SQLite tùy chọn |
| Template/design pack | Các bố cục và style có thể cài thêm | JSON, SVG, CSS tokens |
| Renderer và validator | Dùng chung với SaaS để bố cục, kiểm tra và xuất PNG | TypeScript packages, SVG, resvg-js |
| Image provider | Cho phép host/CLI dùng model hoặc API sinh ảnh mà người dùng cấu hình | Provider adapter, Sharp |

**Nhóm MCP tools tối thiểu:** `analyze_content`, `suggest_formats`, `list_templates`, `create_document`, `generate_asset`, `apply_operations`, `render_preview`, `validate_document`, `export_document`. Tool trả dữ liệu có cấu trúc hoặc đường dẫn file; thao tác làm thay đổi tài liệu phải kiểm tra schema và phạm vi sửa.

**Vai trò của Skill:** mô tả quy trình thiết kế infographic, tiêu chí chọn format theo nội dung, giới hạn độ dài chữ, cách dùng hình minh họa, các lỗi cần tự kiểm tra và cách yêu cầu tool sửa có mục tiêu. Skill cần chứa ví dụ cho nhiều loại nội dung, tránh chỉ có một prompt chung.

**Lưu ý về “tận dụng LLM Subscription”:** MCP/Skill có thể sử dụng khả năng suy luận của AI host mà người dùng đã đăng ký, nếu host đó hỗ trợ gọi MCP/tool. Điều này không tự động cấp quyền gọi API model sinh ảnh hoặc API LLM độc lập. Nếu workflow cần sinh hình bằng dịch vụ ngoài, người dùng phải có quyền truy cập tương ứng hoặc dùng provider khác. Phạm vi hỗ trợ sẽ được ghi rõ theo từng host/provider khi triển khai.

## 7. Lõi dùng chung và kiến trúc đề xuất

### 7.1. Biểu diễn dữ liệu

- **`ContentSpec`:** tiêu đề, mục tiêu, đối tượng đọc, các ý chính, dữ liệu định lượng, nguồn và thứ tự ưu tiên.
- **`DesignPlan`:** loại infographic, số lượng ảnh, template, tỷ lệ, phong cách và ánh xạ nội dung vào từng vùng.
- **`DocumentSpec`:** danh sách layer, vị trí, text, shape, chart, image, theme, liên kết dữ liệu và metadata phiên bản.
- **`AssetManifest`:** file ảnh gốc, hình đã xử lý, prompt, provider và quyền sử dụng.

Các định dạng trên có JSON Schema và `schemaVersion`. Đầu ra của LLM luôn được kiểm tra cả cấu trúc lẫn quy tắc nội dung trước khi chuyển thành tài liệu thiết kế.

### 7.2. Cấu trúc triển khai

```text
apps/
  web/             SaaS frontend
  api/             SaaS API
  worker/          SaaS image/render jobs
  cli/             CLI chạy local
  mcp/             MCP server chạy local
packages/
  schemas/         ContentSpec, DesignPlan, DocumentSpec
  core/            operations, layout, validators
  templates/       template và style packs
  renderer/        DocumentSpec -> SVG/PNG
  providers/       adapter LLM và image model
skills/
  infographic/     SKILL.md và ví dụ
```

**Tech stack tổng thể đề xuất:** TypeScript monorepo với pnpm; Next.js/React cho SaaS web; Fastify cho API; PostgreSQL cho dữ liệu SaaS; Redis/BullMQ cho job; object storage tương thích S3 cho asset; MCP TypeScript SDK cho MCP server; Commander cho CLI; SVG/resvg-js cho render. Việc chọn một ngôn ngữ cho lõi giúp SaaS và MCP/CLI dùng chung thuật toán và schema.

### 7.3. Nguyên tắc xử lý

- Text quan trọng và số liệu là dữ liệu có cấu trúc, được ứng dụng render thành chữ thật.
- Chart được dựng từ dataset; model sinh ảnh không được tự vẽ biểu đồ chứa số liệu cần chính xác.
- LLM đề xuất nội dung và phương án; validator kiểm tra ràng buộc; renderer tạo file cuối.
- Mỗi lần chỉnh sửa có target và phạm vi thay đổi; tránh sinh lại toàn bộ khi chỉ sửa một khối.
- Preview và export lấy từ cùng `DocumentSpec` và renderer để giảm sai khác.
- Provider AI được thay qua adapter; core không phụ thuộc một model cụ thể.

## 8. Phương pháp sinh infographic cần thử nghiệm

| Phương pháp | Cách thực hiện | Mục đích thử nghiệm |
|---|---|---|
| A. Sinh nguyên ảnh | Đưa nội dung và yêu cầu thiết kế trực tiếp vào model sinh ảnh | Baseline nhanh; đo lỗi chữ/số và khả năng sửa |
| B. Sinh ảnh không chữ | Model tạo bố cục/illustration với vùng trống; renderer chèn chữ thật | Đo cải thiện độ chính xác chữ và thẩm mỹ |
| C. Template có cấu trúc | LLM tạo `ContentSpec`/`DesignPlan`; engine dựng text, chart, shape; model chỉ tạo asset | Đo độ đúng, khả năng chỉnh sửa và ổn định |
| D. Sinh từng thành phần | Sinh background, icon và illustration riêng rồi ghép theo layout | Đo mức đa dạng thiết kế và chi phí |
| E. Sửa vùng ảnh | Crop/mask một vùng raster và ghép kết quả | Đo khả năng sửa cục bộ, nếu đủ thời gian |

Ở tất cả phương pháp, dùng cùng một nội dung gốc, cùng yêu cầu về tỷ lệ và mục tiêu truyền thông. Ghi model, prompt, tham số, số lần thử và thời điểm thực nghiệm. Không cần dùng đủ tất cả phương pháp trong sản phẩm cuối; cần có bằng chứng so sánh để chọn pipeline phù hợp.

## 9. Kiểm thử và đánh giá

### 9.1. Bộ dữ liệu thử nghiệm

- Khoảng 20–30 brief tiếng Việt thuộc các nhóm quy trình, so sánh, danh sách và thống kê.
- Mỗi brief có văn bản gốc, các ý bắt buộc, số liệu/đơn vị cần giữ và mẫu đối chiếu.
- Một số brief dài hoặc mơ hồ để kiểm tra việc tóm tắt, chia nhiều ảnh và yêu cầu người dùng xác nhận.
- Một số tác vụ sửa cụ thể: đổi tiêu đề, sửa số liệu, đổi style, thay minh họa, đổi bố cục.

### 9.2. Chỉ số đánh giá

| Tiêu chí | Cách đo |
|---|---|
| Độ đúng nội dung | Tỷ lệ ý bắt buộc được giữ; số thông tin không có trong nguồn |
| Độ đúng chữ và số liệu | Lỗi chính tả, ký tự biến dạng, số/đơn vị sai trên ảnh cuối |
| Chất lượng thị giác | Người đánh giá chấm bố cục, màu sắc, phân cấp thị giác và sức hấp dẫn |
| Khả năng đọc | Tỷ lệ text tràn, chữ quá nhỏ, tương phản kém |
| Tính đa dạng | Mức khác nhau có ý nghĩa về bố cục và style giữa các phương án |
| Khả năng chỉnh sửa | Tỷ lệ tác vụ sửa hoàn thành, số thành phần khác bị thay đổi ngoài ý muốn |
| Hiệu quả | Thời gian tạo, số lần sinh lại, chi phí API và dung lượng đầu ra |
| Tính nhất quán hai sản phẩm | Cùng `DocumentSpec` cho kết quả render tương đương trong SaaS và CLI |

So sánh hai baseline chính: **(1) yêu cầu AI host tạo infographic trực tiếp** và **(2) AI host dùng Skill + MCP/CLI của đề tài**. Thực nghiệm cần giữ cùng brief và tiêu chí đánh giá. Với chất lượng thị giác, nên chấm ẩn tên phương pháp để giảm thiên lệch.

### 9.3. Kiểm thử phần mềm

- Unit test cho schema, operation, layout, validator và chuyển đổi dữ liệu.
- Test ảnh chuẩn cho renderer với font tiếng Việt, nhiều tỷ lệ và nội dung sát giới hạn.
- Integration test cho luồng SaaS và MCP/CLI trên cùng fixture.
- E2E cho luồng tạo → duyệt → sửa → xuất.
- Thử nghiệm với provider thật trên một tập nhỏ có kiểm soát chi phí; CI sử dụng provider giả lập.

**Tech stack kiểm thử:** Vitest, Playwright, fixture JSON và công cụ so sánh ảnh.

## 10. Phạm vi MVP và mở rộng

### 10.1. MVP bắt buộc

**SaaS:** nhập văn bản, phân tích và duyệt dàn ý, gợi ý format/style, ít nhất ba họ infographic, tạo hai phương án, preview, editor cho text/shape/image/chart cơ bản, lưu dự án, kiểm tra chất lượng thiết yếu và xuất PNG.

**MCP/CLI + Skill:** cài được độc lập, có tài liệu sử dụng, nhận nội dung và sinh `DocumentSpec`, gọi các tool dựng/xem trước/sửa/kiểm tra/xuất PNG, cho AI host áp dụng quy trình trong Skill.

**Nghiên cứu:** triển khai và so sánh tối thiểu ba phương pháp A, B, C ở mục 8; có bộ brief, tiêu chí đánh giá và báo cáo kết quả.

### 10.2. Có thể mở rộng sau MVP

- Nhập PDF/DOCX/URL/CSV; trích xuất bảng và nguồn tự động.
- Xuất PDF/SVG, nhiều tỷ lệ và bộ ảnh carousel.
- Brand kit, template tự tạo, design system theo thương hiệu.
- Chỉnh sửa raster bằng mask, tạo sticker nền trong suốt.
- Batch generation từ nhiều bài viết hoặc dataset.
- Cộng tác nhiều người, bình luận, quy trình phê duyệt.
- Nhiều nhà cung cấp LLM/image model, chạy model local.
- Hỗ trợ infographic tương tác hoặc animation.
- Tích hợp CMS, Google Drive/Sheets hoặc lịch đăng mạng xã hội.

Các mục mở rộng được chọn theo thời gian và kết quả kiểm chứng MVP; không tính là điều kiện để hoàn thành đồ án.

## 11. Kế hoạch thực hiện tham khảo

| Giai đoạn | Công việc chính | Kết quả cần có |
|---|---|---|
| 1. Khảo sát và chốt phạm vi | Khảo sát người dùng, chọn nhóm nội dung, định nghĩa tiêu chí đánh giá | Use cases, bộ brief, yêu cầu chức năng |
| 2. Thiết kế lõi | `ContentSpec`, `DesignPlan`, `DocumentSpec`, template và renderer đầu tiên | Tạo PNG từ một tài liệu JSON |
| 3. SaaS cơ bản | Nhập nội dung, duyệt dàn ý, chọn template, preview, lưu dự án | Luồng tạo infographic đầu cuối |
| 4. Editor và AI | Chỉnh layer, gợi ý style, sinh asset, phiên bản và kiểm tra | Sửa được thiết kế sau khi tạo |
| 5. MCP/CLI + Skill | CLI, MCP tools, Skill và ví dụ cài đặt | Tạo cùng loại infographic từ AI host |
| 6. Thực nghiệm | Chạy các phương pháp A/B/C, chấm kết quả, sửa các lỗi chính | Bảng so sánh và lựa chọn pipeline |
| 7. Hoàn thiện | Kiểm thử, tối ưu, triển khai SaaS demo, viết báo cáo | Hai sản phẩm, tài liệu chạy, báo cáo và demo |

Các giai đoạn có thể chồng lấn. Nên chứng minh sớm việc **cùng một `DocumentSpec` render được từ SaaS và CLI**, vì đây là điểm nối kỹ thuật quan trọng nhất của hai ứng dụng.

## 12. Sản phẩm bàn giao và tiêu chí hoàn thành

### 12.1. Sản phẩm bàn giao

1. Ứng dụng SaaS demo có thể truy cập và thực hiện luồng tạo, sửa, xuất infographic.
2. Gói CLI và MCP server có hướng dẫn cài đặt, cấu hình và ví dụ sử dụng.
3. Skill mô tả quy trình tạo infographic và các nguyên tắc kiểm tra chất lượng.
4. Bộ core dùng chung: schema, template, layout, renderer, validator và provider adapters.
5. Bộ dữ liệu thử nghiệm, kết quả so sánh phương pháp và báo cáo đồ án.

### 12.2. Tiêu chí chấp nhận đề xuất

- Từ một bài viết tiếng Việt hợp lệ, cả SaaS và MCP/CLI đều tạo được infographic PNG.
- Người dùng duyệt dàn ý trước khi tạo và sửa được ít nhất text, màu, ảnh và số liệu biểu đồ.
- Chữ tiếng Việt và số liệu trong phương pháp có cấu trúc được render từ dữ liệu đã duyệt.
- Có ít nhất hai phương án thiết kế để so sánh trên cùng nội dung.
- Có đánh giá trực tiếp với baseline “yêu cầu AI tạo infographic” và báo cáo cả trường hợp kết quả chưa tốt.
- Dự án đã lưu mở lại được; file xuất phản ánh phiên bản người dùng đã chọn.

## 13. Rủi ro chính và hướng xử lý

| Rủi ro | Hướng xử lý |
|---|---|
| Model sinh ảnh vẽ chữ sai | Giữ chữ/số liệu trong layer do renderer dựng; dùng ảnh AI cho phần minh họa |
| LLM tóm tắt sai hoặc thêm dữ kiện | Duyệt dàn ý, liên kết nguồn, kiểm tra số liệu trước khi render |
| Bố cục tràn chữ | Giới hạn template, đo text, điều chỉnh câu hoặc cảnh báo |
| Hai sản phẩm phát triển lệch nhau | Dùng chung schema/core/renderer và một bộ fixture kiểm thử |
| Subscription không cho phép gọi API trực tiếp | Để AI host thực hiện suy luận qua MCP; công khai yêu cầu riêng của image provider |
| API sinh ảnh chậm/đắt hoặc không ổn định | Job bất đồng bộ, giới hạn retry, cache asset, fallback icon/ảnh có sẵn |
| Phạm vi editor quá lớn | Chốt một tập layer và operation vừa đủ cho infographic |

## 14. Tài liệu tham khảo kỹ thuật

- [OpenDesign repository](https://github.com/nexu-io/open-design): tham khảo cách tổ chức Skill, template, design system và kết nối agent bằng CLI/MCP; không sao chép phạm vi đa loại artifact.
- [MCP TypeScript SDK](https://ts.sdk.modelcontextprotocol.io/v2/): tài liệu tạo MCP server và tool.
- [Next.js App Router](https://nextjs.org/docs/app): nền tảng giao diện SaaS.
- [Fastify validation](https://fastify.dev/docs/latest/Reference/Validation-and-Serialization/): API và kiểm tra dữ liệu theo schema.
- [resvg-js](https://github.com/thx/resvg-js): dựng PNG từ SVG.

Các công nghệ nêu trên là đề xuất triển khai, không phải yêu cầu bắt buộc của đề bài. Việc chốt provider AI và phiên bản thư viện cần dựa trên thử nghiệm thực tế của nhóm.
