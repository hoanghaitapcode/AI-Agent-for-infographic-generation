# PROPOSAL ĐỒ ÁN TỐT NGHIỆP — INFOCRAFT VI

**Tên đề tài:** Nghiên cứu và xây dựng hệ thống tạo sinh, chỉnh sửa infographic tiếng Việt có cấu trúc và kiểm soát tính nhất quán.

**Tên tiếng Anh:** Structured Vietnamese Infographic Generation and Editing with Consistency Control.

**Ngày lập:** 10/09/2026. **Trạng thái:** đề xuất thiết kế, chưa phải kết quả thực nghiệm.

**Giả định kế hoạch (cập nhật 14/09/2026):** nhóm 4 sinh viên, 15 tuần, mỗi người khoảng 12–15 giờ/tuần; có kiến thức web cơ bản. Demo kiểm chứng hướng đi ở cuối tuần 3. Xem [phân công chi tiết cho 4 người](./phan_cong_cong_viec_4_nguoi.md). Nếu thời hạn khác, giảm phạm vi theo mục 12.

## 1. Tóm tắt đề xuất

InfoCraft VI là ứng dụng web giúp người dùng chuyển nội dung tiếng Việt thành infographic có thể chỉnh sửa. Người dùng nhập nội dung, kiểm tra dàn ý, chọn phong cách rồi nhận một thiết kế gồm văn bản, biểu đồ, hình khối và hình minh họa riêng biệt. Sau đó họ có thể yêu cầu: “đổi tiêu đề”, “cập nhật số liệu”, “thay hình minh họa thứ hai”, trong khi những thành phần không liên quan được bảo toàn theo quy tắc của hệ thống.

Giải pháp kết hợp mô hình ngôn ngữ để hiểu nội dung và đề xuất thao tác; bộ bố cục và bộ dựng hình để kiểm soát thiết kế; GPTi2 Store để sinh hoặc sửa hình minh họa. Tài liệu thiết kế có cấu trúc là dữ liệu gốc. PNG/PDF chỉ là các bản xuất.

Giá trị chính của đồ án là cơ chế chỉnh sửa có phạm vi, ràng buộc và lịch sử kiểm chứng được. Nhóm không cần huấn luyện mô hình sinh ảnh từ đầu. Đóng góp nghiên cứu nằm ở thiết kế biểu diễn, thuật toán điều phối chỉnh sửa và thực nghiệm so sánh.

## 2. Bài toán, đối tượng và cơ hội

### 2.1. Bài toán cụ thể

Khi một infographic chỉ tồn tại dưới dạng ảnh raster, chữ, biểu đồ và hình minh họa cùng nằm trong lưới pixel. Việc yêu cầu mô hình sửa một chi tiết không cung cấp cho ứng dụng một hợp đồng rõ ràng về những thành phần phải giữ nguyên. Mức độ phát sinh thay đổi ngoài ý muốn cần được đo trên mô hình thực tế, không mặc định mọi công cụ đều thất bại.

Ví dụ xuyên suốt: người dùng đã duyệt infographic về “Quy trình thực hiện đồ án”. Họ chỉ muốn đổi bước 3 thành “Thực nghiệm và đánh giá”. Một kết quả tốt phải thay đúng nội dung, giữ các bước còn lại, không làm đổi logo, không sinh lại hình minh họa và không mất bản trước.

### 2.2. Ngách ưu tiên

**Khách hàng thử nghiệm ban đầu:** sinh viên, giảng viên và người làm nội dung đào tạo bằng tiếng Việt. Công việc tập trung vào tóm tắt kiến thức, mô tả quy trình và trình bày kết quả khảo sát nhỏ.

Lý do chọn: nhóm dễ tiếp cận để phỏng vấn và thử nghiệm; nội dung có thể chuẩn bị nguồn đối chiếu; yêu cầu bố cục có thể giới hạn; sửa chữ và số liệu là tác vụ dễ quan sát. Đây là lựa chọn phục vụ kiểm chứng sản phẩm, chưa phải kết luận về quy mô thị trường.

Tuần đầu phỏng vấn 5–8 người: họ tạo infographic gì, sửa gì nhiều nhất, mất bao lâu, lỗi nào khiến phải làm lại, định dạng đầu ra cần dùng. Thu thập 10 ví dụ đã ẩn dữ liệu riêng tư. Chỉ chốt tính năng dựa trên các tác vụ lặp lại.

### 2.3. Đối chiếu sản phẩm hiện có

| Nhóm/công cụ | Khả năng liên quan | Hệ quả đối với đề tài |
|---|---|---|
| Luồng sinh/sửa toàn ảnh | Tạo hình trực tiếp từ mô tả; đầu ra là ảnh | Dùng làm baseline cho chi phí, chất lượng và độ ổn định qua các lần sửa |
| Napkin | Chuyển văn bản thành visuals, chỉnh sửa các thành phần và xuất nhiều định dạng | “AI tạo infographic chỉnh sửa được” đã có sản phẩm triển khai |
| Piktochart AI | Tạo infographic từ nội dung, có trình chỉnh sửa text, màu, ảnh, font và bố cục | Không thể lấy riêng tính năng tạo từ prompt hoặc editor làm tuyên bố mới |
| InfoCraft VI đề xuất | Chỉnh sửa tiếng Việt có ràng buộc; truy vết số liệu; đo thay đổi giữa phiên bản | Tập trung vào một quy trình hẹp và chứng minh chất lượng bằng thực nghiệm |

Thông tin sản phẩm được kiểm tra từ [Napkin](https://www.napkin.ai/) và [Piktochart AI](https://piktochart.com/ai-infographic/). Chưa thực hiện benchmark trực tiếp các sản phẩm này. Không suy luận rằng họ thiếu tính năng chỉ vì trang giới thiệu không đề cập.

## 3. Mục tiêu và đóng góp của đồ án

### 3.1. Mục tiêu sản phẩm

1. Tạo bản nháp infographic tiếng Việt từ nội dung có sẵn trong một quy trình đơn giản.
2. Cho phép sửa trực tiếp hoặc bằng câu lệnh tiếng Việt trên những thành phần xác định.
3. Bảo toàn các thuộc tính đã khóa và phát hiện thay đổi ngoài phạm vi cho phép.
4. Giữ dữ liệu biểu đồ, giá trị hiển thị và thông tin nguồn đồng bộ.
5. Lưu, khôi phục và so sánh các phiên bản; xuất PNG/PDF có chữ tiếng Việt đọc được.

### 3.2. Ba đóng góp kỹ thuật dự kiến

**Biểu diễn infographic có ngữ nghĩa:** tài liệu chứa đối tượng có ID ổn định, vai trò nội dung, liên kết nguồn, dữ liệu biểu đồ, token phong cách và ràng buộc chỉnh sửa. Nó chứa nhiều thông tin hơn một ảnh hoặc danh sách hình vẽ thuần túy.

**Cơ chế chỉnh sửa có kiểm soát:** chuyển câu lệnh thành thao tác có kiểu dữ liệu, xác định tập đối tượng được phép thay đổi, tính các thành phần phụ thuộc, kiểm tra ràng buộc, xem trước và lưu phiên bản. Phần mềm thực thi và kiểm tra; LLM chỉ đề xuất.

**Bộ đánh giá tiếng Việt:** các nội dung nguồn và chuỗi yêu cầu sửa được gán nhãn, kèm phép đo hoàn thành tác vụ, bảo toàn thành phần, đúng số liệu, độ đọc được, thời gian và chi phí.

Đây là đóng góp phù hợp với đồ án hệ thống ứng dụng có thực nghiệm. Không tuyên bố thuật toán nền tảng mới hay chất lượng vượt mọi công cụ thương mại nếu chưa có khảo sát và đối chứng đủ mạnh. Cần thống nhất với giảng viên rằng phạm vi này đáp ứng yêu cầu học thuật của ngành.

### 3.3. Câu hỏi nghiên cứu

- **RQ1:** Biểu diễn có cấu trúc và chỉnh sửa có ràng buộc giảm thay đổi ngoài ý muốn như thế nào so với sửa toàn ảnh?
- **RQ2:** Cơ chế kiểm tra phạm vi cải thiện độ tin cậy bao nhiêu so với để LLM viết lại toàn bộ tài liệu thiết kế?
- **RQ3:** Quy trình đề xuất ảnh hưởng thế nào tới thời gian hoàn thành và số lần sửa lại của người dùng tiếng Việt?

## 4. Tính năng và phạm vi

### 4.1. MVP bắt buộc

| Tính năng | Hành vi người dùng nhìn thấy | Phần triển khai chính |
|---|---|---|
| Tạo từ nội dung tiếng Việt | Dán nội dung, kiểm tra dàn ý rồi tạo thiết kế | LLM tạo content spec; ứng dụng chọn bố cục |
| Ba họ bố cục | Quy trình 3–6 bước; so sánh hai đối tượng; thống kê đơn giản | Khoảng 6 template tổng cộng, có giới hạn nội dung |
| Editor theo thành phần | Chọn, sửa chữ, đổi màu, di chuyển và khóa đối tượng | Canvas với text/shape/chart/image/group |
| Chỉnh sửa bằng tiếng Việt | “Thay tiêu đề”, “đổi hình ở bước 2” | Bộ lệnh hữu hạn, gắn với ID hoặc đối tượng đang chọn |
| Khóa thuộc tính | Giữ vị trí, kích thước, nội dung hoặc tài sản ảnh | Validator kiểm tra cả thuộc tính trực tiếp và token kế thừa |
| Biểu đồ từ dữ liệu | Sửa bảng giá trị, biểu đồ và nhãn cập nhật đồng bộ | Dữ liệu có cấu trúc; bar chart và các ô chỉ số |
| Hình minh họa AI | Sinh/thay riêng một hình phù hợp phong cách | GPTi2 adapter, ảnh nền trong suốt nếu kiểm chứng đạt |
| Lịch sử phiên bản | So sánh trước/sau, hoàn tác, khôi phục | Snapshot, patch và tham chiếu asset bất biến |
| Lưu và xuất | Mở lại dự án, xuất PNG/PDF | Lưu tài liệu gốc; dựng bản xuất từ cùng dữ liệu |
| Tiến độ và chi phí | Biết hình đang chờ, lỗi hoặc hoàn thành; xem số tiền dùng | Job bền vững, trạng thái và log chi phí |

Biểu đồ là đối tượng chỉnh sửa qua bảng dữ liệu và bảng thuộc tính. MVP không cần cho kéo sửa từng vạch chia trục như trong công cụ vector chuyên nghiệp.

### 4.2. Tính năng nổi trội để trình diễn

**Sửa đúng phần được yêu cầu.** Khi chọn tiêu đề và yêu cầu rút ngắn, ứng dụng sửa text object. Không có lý do gọi API sinh ảnh. Các đối tượng khác được giữ nguyên và có báo cáo diff để kiểm chứng.

**Sửa số liệu có liên kết.** Nếu một giá trị xuất hiện ở biểu đồ và ô tóm tắt, cả hai cùng đọc một trường dữ liệu. Thay nguồn dữ liệu làm cập nhật các thành phần liên quan; đây là thay đổi hợp lệ trong tập phụ thuộc, không phải lỗi mất nhất quán.

**Giữ phong cách qua nhiều phiên bản.** Màu, font, cỡ chữ, khoảng cách và cách trình bày biểu đồ lấy từ một bộ token. Hình AI được tái sử dụng theo asset ID; khi cần hình mới thì dùng mô tả phong cách và ảnh tham chiếu nếu có. Mức nhất quán hình AI mới vẫn cần người dùng đánh giá.

**Hiển thị thay đổi trước khi áp dụng.** Người dùng thấy “sửa 1 tiêu đề, 0 thay đổi bố cục, 0 lượt sinh ảnh”. Thao tác trực tiếp đơn giản có thể áp dụng ngay với undo; kết quả sinh ảnh và thay đổi rộng có preview.

### 4.3. Sau MVP, chọn tối đa một nhánh

- Chuyển cùng nội dung sang hai tỉ lệ bằng template tương ứng, giữ ID nội dung và phong cách.
- Sửa một vùng trong ảnh minh họa bằng crop và compositing có mask.
- Nhập bảng CSV đơn giản, có bước xác nhận cột và đơn vị.

Không đưa đồng thời cả ba vào cam kết ban đầu. Không đưa OCR PDF dài, cộng tác thời gian thực, thanh toán, mobile app, marketplace template hoặc chuyển mọi ảnh phẳng thành layer vào MVP.

## 5. Vai trò và khả năng tích hợp GPTi2 Store

### 5.1. Kết luận khả thi

GPTi2 Store là ứng viên để cung cấp hình minh họa cho prototype. Tài liệu người dùng cung cấp mô tả generation, edits, ảnh trong suốt, async jobs và idempotency. Những khả năng này phù hợp để tạo asset độc lập. Tuy nhiên, đọc tài liệu không tương đương kiểm chứng chất lượng, SLA hoặc hành vi API thực tế.

Tài liệu đã cung cấp không nêu text LLM endpoint cho phân tích nội dung/tool calling. Dự án cần thêm một nhà cung cấp mô hình ngôn ngữ, hoặc mô hình tự chạy nếu nhóm có điều kiện. Không suy ra khả năng chat chỉ từ cụm từ “tương thích OpenAI SDK”.

### 5.2. Các điểm phải xác minh

| Khả năng/giới hạn trong tài liệu được gửi | Cách thiết kế đề xuất |
|---|---|
| Generation trả b64; async có thể trả URL | Adapter chuẩn hóa thành asset nội bộ |
| Có background transparent | Kiểm tra alpha thật và chất lượng mép trên nhiều màu nền |
| Có edits và ảnh tham chiếu | Dùng để thay một image layer; không mặc định sẽ giữ nguyên mọi pixel ngoài ý muốn |
| Chưa mô tả mask hoặc seed điều khiển ổn định | Không giả định có inpainting bằng mask hay tái lập ảnh bằng seed |
| Tài liệu gửi yêu cầu high qua jobs | Chọn async cho mọi tác vụ sinh ảnh trong ứng dụng |
| Ảnh tạm có thời hạn lưu | Tải và lưu ngay vào kho của ứng dụng trước khi đánh dấu asset sẵn sàng |
| Có idempotency | Lưu key trước khi gọi; retry cùng thao tác giữ nguyên key; chủ động sinh phương án mới dùng key mới |
| Có rate limit và giới hạn job | Hàng đợi có concurrency cấu hình được; xử lý Retry-After |
| Các tuyến GPT Image/Nano khác schema | MVP chỉ tích hợp một tuyến; không dùng chung DTO giữa các endpoint khác nhau |

Trang công khai và bản dán có điểm khác nhau, chẳng hạn giới hạn prompt; trang công khai còn đề cập phụ thu ảnh tham chiếu. Vì vậy không chốt chi phí sửa ảnh từ riêng giá generation. Công cụ duyệt web chưa đọc được trực tiếp JSON tại `/v1/models` và `/v1/pricing` trong lần khảo sát này; chưa gọi API sinh ảnh có xác thực. Các điểm trên cần contract test ở tuần 1. [Trang GPTi2 Store](https://gpti2.store/)

Thông tin tên model/backend của bên thứ ba chỉ được ghi nhận là mô tả của nhà cung cấp. Kiểm tra điều khoản sử dụng, quyền dùng đầu ra và cách lưu dữ liệu trước khi mở thử nghiệm công khai.

### 5.3. Thử nghiệm tích hợp trong hai ngày đầu

Chuẩn bị 10 brief minh họa, thử generation, transparent, edits có tham chiếu và async; ghi request/response đã bỏ secret, kích thước thực, độ trễ, chi phí, lỗi và chất lượng. Thử retry với cùng idempotency key, khởi động lại worker và tải asset về kho riêng. Chỉ thử các tham số được tài liệu hoặc endpoint capabilities xác nhận.

Điều kiện tiếp tục dùng provider: các tuyến cần cho MVP hoạt động ổn định ở mức tải demo; đủ ảnh được nhóm đánh giá phù hợp; retry không tạo thêm job tính phí trong ca kiểm tra; asset lưu được và hiển thị/export đúng. Nếu transparent không đạt, giảm phạm vi sang hình trong khung hoặc dùng icon có sẵn. Nếu dịch vụ không đạt, thay adapter; editor và nghiên cứu chỉnh sửa có cấu trúc vẫn tiếp tục.

## 6. Kiến trúc hệ thống

```mermaid
flowchart TD
    U[Người dùng: nội dung và câu lệnh] --> UI[React editor]
    UI --> API[Backend Go]
    API --> LLM[Text LLM: content spec và đề xuất thao tác]
    LLM --> V[Validator: schema, phạm vi, ràng buộc]
    V --> D[Tài liệu có cấu trúc và phiên bản]
    D --> R[Bố cục và renderer]
    R --> UI
    API --> Q[Job worker]
    Q --> IMG[GPTi2 Store]
    IMG --> S[Kho asset riêng]
    S --> D
    D --> E[Export PNG/PDF]
```

Chọn modular monolith: một codebase backend, có thể chạy API và worker thành hai tiến trình. PostgreSQL giữ dự án, phiên bản và job; kho object lưu ảnh. Không cần microservices hoặc vector database cho MVP.

| Thành phần | Lựa chọn đề xuất | Lý do/giới hạn |
|---|---|---|
| Frontend | Next.js App Router + React + TypeScript | Một ứng dụng Next.js; editor/canvas chạy trong Client Components |
| Canvas | Fabric.js | Dùng đối tượng tương tác; spike text tiếng Việt và export trước khi chốt |
| Backend | Go + chi; pgx/sqlc và migration SQL | Go sở hữu nghiệp vụ, quyền, validation, DB và các lệnh gọi AI |
| Text LLM | Provider hỗ trợ structured output | Chọn sau benchmark 30 câu lệnh tiếng Việt; không khóa cứng tên model |
| Chart | Bộ dựng SVG/canvas giới hạn; Vega-Lite là hướng mở rộng | Dựng từ dữ liệu; giới hạn bar chart/ô chỉ số cho MVP |
| Lưu trữ | PostgreSQL + kho object tương thích S3 hoặc thư mục local cho demo | Tách document khỏi bytes của asset |
| Job | River + PostgreSQL, kèm generation record của ứng dụng | Hàng đợi dùng chung; giữ provider job ID và idempotency để tiếp tục sau restart |
| Tiến độ | TanStack Query polling nội bộ; SSE nếu cần | Zustand quản lý bản nháp editor; không để refetch ghi đè thay đổi chưa lưu |
| Deploy | Supabase cho PostgreSQL/Storage, CI và host FE/Go | Cố định font, dependency và cấu hình render; xem bản tech stack cập nhật |

[Fabric.js](https://fabricjs.com/docs/) là thư viện canvas được đề xuất để khảo sát. [Vega-Lite](https://vega.github.io/vega-lite/) mô tả biểu đồ bằng JSON và ánh xạ dữ liệu thành các thuộc tính đồ họa. Structured output giúp giới hạn dạng phản hồi, nhưng ứng dụng vẫn phải kiểm tra giá trị và ngữ nghĩa, như lưu ý trong [tài liệu Google](https://ai.google.dev/gemini-api/docs/structured-output).

### 6.1. Biểu diễn tài liệu

Ví dụ rút gọn, không phải schema hoàn chỉnh:

```json
{
  "schemaVersion": 1,
  "documentId": "doc-01",
  "revision": 7,
  "canvas": {"width": 1080, "height": 1440},
  "theme": {"font": "Noto Sans", "primary": "#126B5E"},
  "elements": [
    {
      "id": "step-3-title",
      "kind": "text",
      "role": "stepTitle",
      "text": "Thực nghiệm và đánh giá",
      "sourceRefs": ["source-01:p3"],
      "frame": {"x": 80, "y": 620, "w": 400, "h": 80},
      "locks": {"position": true, "size": true, "content": false}
    },
    {
      "id": "step-3-art",
      "kind": "image",
      "assetId": "asset-42",
      "frame": {"x": 650, "y": 560, "w": 250, "h": 250}
    }
  ]
}
```

Document schema của ứng dụng là nguồn dữ liệu chuẩn. Fabric object được dựng từ schema; không phụ thuộc hoàn toàn vào JSON nội bộ của một thư viện. Renderer và template có version để có thể tái tạo bản cũ.

Chart lưu `datasetId`, trường giá trị, đơn vị, quy tắc làm tròn và nguồn. Một label suy ra từ chart tham chiếu cùng dữ liệu. Asset lưu hash nội dung, phiên bản, kích thước, prompt và metadata provider đã bỏ thông tin nhạy cảm. Không ghi đè bytes của asset đang được phiên bản cũ tham chiếu.

Các bảng chính: `projects`, `documents`, `document_versions`, `assets`, `sources`, `datasets`, `jobs`, `usage_events`. Mỗi thao tác và job có ID truy vết; quyền đọc/ghi kiểm tra theo chủ dự án.

### 6.2. Luồng tạo mới

1. Nhận văn bản, mục đích và lựa chọn bố cục. Đầu vào chỉ có chủ đề được đánh dấu là yêu cầu soạn nháp, không phải nội dung đã kiểm chứng.
2. LLM trích xuất tiêu đề, nhóm ý, dữ liệu và nguồn vào content spec. Không tự bổ sung số liệu để lấp chỗ trống.
3. Người dùng kiểm tra dàn ý và số liệu. Nguồn chưa có thì để trống hoặc đánh dấu thiếu; không tạo trích dẫn giả.
4. Bộ chọn template dùng loại nội dung và số khối. LLM có thể đề xuất template ID nhưng bộ kiểm tra quyết định template có phù hợp giới hạn hay không.
5. Layout engine đo chữ bằng font thực, bố trí các khối và kiểm tra tràn/chồng lấn.
6. Hiển thị bản nháp với icon sẵn có ngay; sinh 1–3 minh họa riêng qua worker, thay placeholder khi xong.
7. Kiểm tra, lưu phiên bản và cho phép export.

### 6.3. Luồng sửa bằng tiếng Việt

Định nghĩa một tập thao tác hữu hạn: `replace_text`, `update_data`, `set_style`, `move_element`, `resize_element`, `replace_asset`, `switch_template`. Không để LLM tự viết mã chạy trên backend.

Ví dụ “Đổi tiêu đề của bước 3 thành Thử nghiệm người dùng” tạo lệnh nội bộ:

```json
{
  "baseRevision": 7,
  "operation": "replace_text",
  "targetId": "step-3-title",
  "value": "Thử nghiệm người dùng",
  "scope": "selected-element"
}
```

Backend kiểm tra quyền, revision, target ID và thuộc tính được phép; áp dụng lên bản sao; tính layout và diff; từ chối nếu phát sinh thay đổi ngoài phạm vi. Nếu câu lệnh mơ hồ như “sửa phần này” mà chưa có vùng chọn, UI yêu cầu chọn đối tượng. Không đánh cược bằng confidence score do LLM tự báo.

Gọi S là tài liệu hiện tại, S' là tài liệu dự kiến và A là tập thuộc tính được phép thay đổi, gồm những phụ thuộc cần thiết đã được xác định. Chấp nhận khi mọi ràng buộc vẫn hợp lệ và `diff(S, S')` là tập con của A. Diff bỏ qua metadata như thời điểm cập nhật nhưng kiểm tra cả thuộc tính hiển thị hiệu dụng, tránh trường hợp đổi theme làm ảnh hưởng gián tiếp tới đối tượng đã khóa.

Nếu text mới không vừa: thử xuống dòng trong khung, giảm cỡ chữ đến ngưỡng tối thiểu; nếu vẫn không đủ thì thông báo xung đột, cho chọn rút gọn nội dung hoặc mở khóa bố cục. Không âm thầm xóa thông tin hoặc dịch chuyển các khối đã khóa.

### 6.4. Thuật toán bố cục khả thi

MVP dùng template có quy tắc, không yêu cầu LLM đoán tọa độ toàn bộ tài liệu. Mỗi template khai báo số vùng, kích thước, độ dài text phù hợp, khoảng cách và vùng dành cho ảnh.

Với một số ít ứng viên, tính điểm phạt theo tràn chữ, chồng lấn không mong muốn, chữ quá nhỏ và mất cân bằng khoảng trắng. Loại ứng viên vi phạm ràng buộc cứng; chọn ứng viên có điểm phạt thấp nhất. Có thể cải thiện thuật toán này dần mà vẫn giữ template ban đầu làm baseline.

Khi sửa cục bộ, chỉ tính lại khối và phần phụ thuộc được phép. Khi người dùng chủ động đổi template hoặc tỉ lệ, vị trí có thể thay đổi trên toàn tài liệu; lúc đó hợp đồng nhất quán là giữ nội dung, dữ liệu và phong cách, không phải giữ từng tọa độ.

### 6.5. Nhất quán: điều gì bảo đảm được?

| Loại | Cách thực hiện | Giới hạn |
|---|---|---|
| Nội dung ngoài phạm vi sửa | Giữ nguyên trường trong document, kiểm tra diff | Nội dung nguồn sai vẫn có thể được giữ nguyên |
| Vị trí/kích thước đã khóa | Validator và layout cục bộ | Khi xung đột, có thể phải từ chối thao tác |
| Hình minh họa cũ | Tái sử dụng đúng asset và transform | Không sinh lại ảnh cũ chỉ để sửa chữ |
| Màu/font của thành phần dựng bằng mã | Theme token có version | Khóa phải tính cả tác động từ token kế thừa |
| Phong cách của ảnh AI mới | Prompt, ảnh tham chiếu, chọn phương án | Không cam kết đồng nhất tuyệt đối |
| Pixel ngoài vùng raster được ghép | Chỉ ghi pixel trong mask | Chỉ đúng trong hệ tọa độ/bộ đệm kiểm soát; bản export qua pipeline khác có thể khác do raster hóa |

### 6.6. Nhánh tùy chọn: sửa cục bộ ảnh raster

Không dùng nhánh này làm điều kiện để demo được. Đối với một image layer, chuyển vùng chọn trên canvas về tọa độ pixel nguồn, crop có padding, gửi crop và yêu cầu sửa tới provider, sau đó ghép kết quả lên bản gốc bằng mask do ứng dụng quản lý.

Trong cùng bộ đệm pixel: `I_out = M * I_edit + (1 - M) * I_original`, với M bằng 0 ở ngoài vùng cho phép. Khi M bằng 0, lấy trực tiếp pixel gốc. Đây là bảo toàn vùng ngoài bằng compositing, không phải bằng lời nhắc cho model.

Crop có thể mất ngữ cảnh; đầu ra có thể sai phối cảnh hoặc kích thước; mask có thể để lại mép ghép. Cần kiểm tra alignment, alpha và vùng feather nằm trong phạm vi cho phép. Việc không thay pixel ngoài mask không chứng minh vật thể bên trong được sửa đúng. Nếu provider chưa xác nhận mask, không gửi tham số mask như thể được hỗ trợ.

## 7. Độ tin cậy, an toàn dữ liệu và vận hành

- API key chỉ nằm trên server, không đưa vào bundle frontend hoặc log. Dự án thử nghiệm dùng ngân sách/ngày và giới hạn số lần sinh.
- Tài liệu đưa vào LLM được coi là nội dung, không phải chỉ thị điều khiển tool. Chỉ thực thi các lệnh trong allowlist sau validation; không chạy HTML/JS/SVG tùy ý do model trả về.
- Job lưu `baseRevision`, `targetId`, idempotency key và provider job ID trước/sau các bước tương ứng. Lỗi mạng khi submit chưa rõ kết quả phải retry cùng key hoặc đối soát; không tạo key mới tùy tiện.
- Worker có lease, heartbeat, retry giới hạn và backoff. Resume job sau restart bằng provider job ID; không tự gửi lại lệnh generation khi chỉ cần poll.
- Tải xong, xác minh định dạng/kích thước và lưu asset thành công rồi mới cập nhật document. Tải ảnh lỗi sau khi provider sinh thành công cần retry tải, không mặc định sẽ được hoàn tiền.
- Nếu tài liệu đã thay đổi trong lúc sinh ảnh, kết quả trở thành phương án chờ; không ghi đè bản mới. MVP có thể dùng kiểm tra revision ở mức toàn document.
- Lưu hash và snapshot cho khôi phục. Undo phần ảnh dùng asset cũ; không gọi model để “vẽ lại bản trước”.
- Nội dung nguồn và file upload có giới hạn dung lượng, kiểm tra MIME; endpoint lấy ảnh chỉ tải từ URL provider hợp lệ. Quyền dự án được kiểm tra trên từng request.
- Bản demo dùng tài liệu công khai hoặc dữ liệu được người tham gia cho phép. Giao diện nói rõ phần nội dung nào gửi tới bên cung cấp AI; có chức năng xóa dự án/asset theo chính sách của nhóm.

## 8. Thiết kế đánh giá học thuật

### 8.1. Bộ dữ liệu

Chuẩn bị 20 brief tiếng Việt, phân bố giữa quy trình, so sánh và thống kê. Mỗi brief có nội dung nguồn, bản dàn ý đã duyệt và 5 yêu cầu sửa: text, dữ liệu hoặc nhãn, màu, hình minh họa và một ca có ràng buộc/xung đột. Với brief không có số liệu, thay ca dữ liệu bằng nhãn tương đương và báo cáo tách nhóm.

Mỗi ca có target, thay đổi mong đợi, thành phần bắt buộc giữ nguyên và tiêu chí thành công. Có tiêu đề dài, dấu tiếng Việt, giá trị 0, đơn vị %, dữ liệu thiếu và lệnh mơ hồ. Dùng tập development riêng để chỉnh prompt; không điều chỉnh theo đáp án tập đánh giá cuối.

### 8.2. Ba cấu hình so sánh

| Cấu hình | Mục đích |
|---|---|
| A — Sinh toàn infographic rồi sửa toàn ảnh qua provider | Baseline cho luồng ảnh phẳng |
| B — Document có cấu trúc nhưng LLM viết lại document mỗi lần sửa; vẫn kiểm tra schema | Đo lợi ích của cấu trúc nhưng chưa có kiểm soát thay đổi ngoài ý muốn |
| C — Document + thao tác có phạm vi + validator | Hệ thống đề xuất |

So sánh B/C dùng cùng tài liệu ban đầu và cùng text LLM. So sánh A/C dùng cùng nội dung nguồn, phong cách yêu cầu và chuỗi sửa; báo cáo khác biệt xuất phát từ toàn bộ pipeline, không gán hết cho một thuật toán. Thiết lập ngân sách retry và điều kiện dừng trước khi chạy. Ghi model, ngày chạy, tham số, lỗi và mức giá thực tế. Lặp lại một tập con để quan sát biến thiên của model.

Khoảng 20 × 5 × 3 = 300 lượt đánh giá sửa ở cấu hình cơ bản; không phải tất cả đều là lượt API sinh ảnh. Thêm các lần tạo ban đầu và thử nghiệm lặp vào ngân sách riêng.

### 8.3. Chỉ số và ngưỡng mục tiêu

Các ngưỡng dưới đây là mục tiêu nghiệm thu đề xuất, chưa phải kết quả đã đạt.

| Chỉ số | Cách đo | Mục tiêu |
|---|---|---|
| Đúng mục tiêu và loại thao tác | So với nhãn target/operation | ≥90% trên tập câu lệnh giới hạn |
| Hoàn thành sửa và giữ phần liên quan ổn định | Đánh giá đồng thời yêu cầu sửa, ràng buộc và độ đọc được | ≥85% lần đầu; báo cáo sau retry riêng |
| Giữ thuộc tính khóa với thao tác đã chấp nhận | Diff trường và giá trị hiệu dụng | 100%; vi phạm là lỗi phần mềm |
| Trung thực với dữ liệu đã duyệt | So dataset, nhãn, phép tính, đơn vị và quy tắc làm tròn | 100% trên bộ test dữ liệu kiểm soát |
| Lỗi bố cục | Tràn khung, chồng lấn không chủ đích, chữ dưới ngưỡng | ≤5% bản nháp trong giới hạn template |
| Sửa trực tiếp không AI | Độ trễ từ thao tác tới cập nhật trên máy demo | p95 <300 ms với tài liệu ≤50 phần tử |
| Sửa bằng lệnh không sinh ảnh | Độ trễ đầu cuối, gồm text LLM | Mục tiêu p95 <15 giây; đo lại sau spike |
| Sinh ảnh | Thời gian chờ, chạy, tải và tỉ lệ lỗi | Báo cáo p50/p95; không cam kết theo quảng cáo |
| Hiệu quả sử dụng | Thời gian hoàn thành tác vụ so baseline | Mục tiêu giảm ≥30%, cần thực nghiệm |
| Chi phí | Tổng phí LLM/ảnh/retry cho một kết quả được chấp nhận | Báo cáo trung vị và các ca tốn nhất |

Đối với A là ảnh phẳng, không thể tính field diff như B/C. Dùng bộ đo chung: vùng không được sửa được gán nhãn trước; so nội dung chữ/số bằng đối chiếu thủ công có OCR hỗ trợ, vị trí khối và đánh giá người chấm. Độ khác pixel/SSIM chỉ là chỉ số phụ vì chữ và nền có thể bị raster hóa khác. Một hệ thống từ chối mọi sửa sẽ giữ nguyên rất tốt nhưng vô dụng, nên luôn báo cáo tỉ lệ từ chối và thành công chung.

“Đúng dữ liệu” nghĩa là trung thực với dữ liệu người dùng đã duyệt, không khẳng định tính đúng đắn của dữ liệu ngoài đời. Liên kết nguồn giúp kiểm tra, không thay thế xác minh sự thật.

### 8.4. Thử nghiệm người dùng

Mời 8–12 người thuộc nhóm mục tiêu làm 3 tác vụ tương đương trên hệ thống và một quy trình đối chứng được chọn trước. Đảo thứ tự dùng công cụ, dùng nội dung khác nhưng tương đương để giảm hiệu ứng học. Đo thời gian, số lần sửa, hoàn thành và chấm mức dễ dùng/nhất quán/thẩm mỹ 1–5. Có hướng dẫn ban đầu như nhau.

Hai người chấm độc lập một tập con kết quả theo rubric. Báo cáo mức đồng thuận, phân bố và các ca thất bại. Mẫu nhỏ mang tính thăm dò; không suy rộng kết quả cho toàn bộ người dùng Việt Nam.

## 9. Kế hoạch demo sớm với giảng viên

### 9.1. Mốc cuối tuần 3

| Thời gian | Sản phẩm cụ thể | Điều kiện hoàn thành |
|---|---|---|
| Tuần 1 | Spike provider, schema v1, editor một template quy trình | Lưu/mở một tài liệu có text, shape và image; thử được API thật nếu có key |
| Tuần 2 | Text LLM tạo content spec, sửa text theo target, validator | Từ nội dung tạo được 4 bước; sửa tiêu đề không đổi các đối tượng còn lại |
| Tuần 3 | Sinh/thay riêng illustration, preview, version, PNG | Demo được tạo → sửa → thay hình → khôi phục → xuất |

Demo sớm chỉ cần một template, một phong cách, một tỉ lệ. Không cần hoàn thiện đăng ký tài khoản hoặc mọi loại chart. Dữ liệu thống kê có thể dùng một template chuẩn bị thêm nếu còn thời gian, không chặn demo chính.

### 9.2. Kịch bản 8–10 phút

1. **1 phút — Vấn đề:** trình bày cùng một yêu cầu sửa trên ví dụ ảnh phẳng đã thử nghiệm. Hiển thị trường hợp thực tế, không dựng lỗi của công cụ đối chứng.
2. **2 phút — Tạo:** nhập 4 bước của quy trình đồ án bằng tiếng Việt, xem dàn ý và tạo infographic. Text/bố cục hiện trước, minh họa có trạng thái riêng.
3. **1 phút — Sửa chữ:** đổi tên bước 3. Hiển thị chỉ một text object thay đổi và không phát sinh lượt sinh ảnh.
4. **1 phút — Khóa:** khóa vị trí và logo; thử tiêu đề quá dài. Hệ thống nêu xung đột hoặc xử lý trong giới hạn, không tự xô lệch bố cục.
5. **2 phút — Thay minh họa:** yêu cầu thay hình ở bước 2. Chỉ một image layer được thay, các phần khác giữ nguyên.
6. **1 phút — Phiên bản:** so sánh, quay lại phiên bản trước và xuất PNG có chữ rõ.
7. **1 phút — Bằng chứng:** đưa bảng số đo ban đầu về số trường thay đổi, thời gian, chi phí và giới hạn còn lại.

Nếu có thêm template thống kê, dùng dữ liệu giả lập ghi rõ “minh họa”: 40/35/25, sửa thành 45/30/25, chứng minh nhãn và biểu đồ cùng đổi. Không trình bày các giá trị này như thống kê thực tế.

### 9.3. Phương án dự phòng minh bạch

Lưu sẵn một dự án và các asset đã sinh thật, kèm video ngắn của lượt gọi API thành công. Nếu dịch vụ chậm hoặc mạng lỗi, dùng dự án này để tiếp tục demo editor, validation và versioning; nói rõ hình đang dùng đã được sinh trước. Không giả lập kết quả chờ thành phản hồi live.

Buổi demo cần chứng minh ba điều: tài liệu thực sự sửa được; hệ thống giữ đúng phần ngoài phạm vi; GPTi2 đã được tích hợp thật hoặc được ghi rõ còn chờ kiểm chứng. Không phụ thuộc vào việc một ảnh mới phải sinh xong ngay trong 10 phút.

## 10. Lộ trình hoàn thiện 15 tuần

| Tuần | Trọng tâm | Đầu ra/nghiệm thu |
|---|---|---|
| 1 | Phỏng vấn, yêu cầu, kiểm chứng GPTi2, schema | Chốt scope, chi phí mẫu và rủi ro API |
| 2–3 | Một luồng chạy xuyên suốt | Demo đầu tiên theo mục 9 |
| 4–5 | Editor, template, theme và font | Ba họ infographic, khoảng 6 template, save/load ổn định |
| 6–7 | Lệnh tiếng Việt, dependency và khóa | Bộ lệnh giới hạn; validator; text overflow; version conflict |
| 8 | Dữ liệu và biểu đồ | Bar chart/ô số liệu, nguồn và cập nhật liên kết |
| 9 | Jobs, lưu asset, usage | Khôi phục worker, retry và kiểm soát ngân sách |
| 10 | Export và hoàn thiện UX | PNG/PDF; font/dấu tiếng Việt; chọn nhánh tùy chọn nếu lõi đã đạt |
| 11–12 | Benchmark | Dữ liệu gán nhãn, kết quả A/B/C và phân tích lỗi |
| 13 | Thử nghiệm người dùng | Bảng kết quả, phản hồi và sửa lỗi ưu tiên |
| 14 | Đóng gói và tài liệu | Triển khai demo, hướng dẫn, báo cáo và video |
| 15 | Dự phòng và bảo vệ | Sửa lỗi quan trọng; diễn tập kịch bản và câu hỏi |

Phân công cập nhật theo tính năng full-stack: TV1 phụ trách tạo dự án và infographic ban đầu; TV2 phụ trách chỉnh sửa và bảo toàn thành phần; TV3 phụ trách sinh/thay hình minh họa; TV4 phụ trách dữ liệu, phiên bản và export. Mỗi người trực tiếp làm Next.js/React, Go, database, AI, kiểm thử và tham gia triển khai trong tính năng của mình. Các phần nền dùng chung; review và ticket hỗ trợ luân phiên để cả nhóm hiểu toàn hệ thống. Xem [bản phân công chi tiết](./phan_cong_cong_viec_4_nguoi.md) và [tech stack Next.js/Go](./techstack_nextjs_golang.md).

Với 4 người × 15 tuần × 12–15 giờ, năng lực kế hoạch khoảng 720–900 giờ. Đây là ước lượng; dành ít nhất 20% thời gian cho tích hợp, lỗi và báo cáo. Giữ phạm vi MVP hiện tại khi tăng nhân sự. Nếu nhóm chưa quen stack, giảm số template và bỏ nhánh raster trước khi tăng giờ cam kết.

## 11. Chi phí và tính khả thi kinh tế

Chưa có báo giá runtime đã xác thực. Trang GPTi2 công khai quảng cáo giá khởi điểm 50đ/ảnh, nhưng không dùng mức thấp nhất làm chi phí đại diện cho mọi chất lượng, kích thước và thao tác sửa. [Nguồn giá giới thiệu](https://gpti2.store/)

Công thức lập ngân sách:

`Tổng phí AI = phí text LLM + Σ phí các lượt sinh/sửa ảnh thực tế + phụ thu liên quan`.

Chi phí một infographic phụ thuộc số asset mới, số phương án bị bỏ và số lần sửa ảnh. Sửa text/màu bằng giao diện không có phí sinh ảnh; sửa bằng câu lệnh vẫn có thể có phí text LLM.

Ví dụ kế hoạch: 200 bản thiết kế × 3 asset mới = 600 lượt; thêm 200 lượt sửa/thử lại và 400 lượt ảnh phục vụ thực nghiệm/tinh chỉnh = 1.200 lượt. Dự phòng thêm 20% tương đương 1.440 lượt tính phí ảnh. Con số này dùng để dự toán, không suy ra trực tiếp từ số lượt benchmark vì nhiều thao tác không cần ảnh.

| Giá bình quân giả định/lượt ảnh | Ngân sách ảnh cho 1.440 lượt |
|---|---:|
| 50đ — kịch bản thấp | 72.000đ |
| 350đ — kịch bản trung gian | 504.000đ |
| 1.500đ — kịch bản cao | 2.160.000đ |

Các mức trên là phân tích độ nhạy, không phải bảng giá đã xác minh. Dự phòng text LLM 300.000–1.000.000đ và hosting/storage 0–900.000đ cho kỳ đồ án; đây là khoản nhóm chủ động phân bổ, cần cập nhật sau tuần 1. Khoảng tổng dự trù theo các giả định là 372.000–4.060.000đ, chưa tính nhân công, thuế/phí thanh toán hoặc giá vượt kịch bản cao. Có thể đặt trần ban đầu 2–3 triệu đồng và điều chỉnh số lượt trước khi tăng ngân sách.

Không cần GPU riêng nếu dùng API. Dùng icon sẵn có và tái sử dụng asset để dành tiền cho thử nghiệm có giá trị. Không lấy 3 ảnh dùng thử làm nguồn tài nguyên cho toàn bộ đồ án.

Khả năng sản phẩm sau đồ án: cho dùng editor/export cơ bản, tính credit cho sinh ảnh và các tác vụ AI; gói nhóm đào tạo có template và theme chung. Đây mới là giả thuyết kinh doanh. Chưa cần cổng thanh toán; trước tiên kiểm tra người dùng có quay lại và có sẵn sàng trả cho quy trình tiết kiệm thời gian hay không.

## 12. Rủi ro và điều chỉnh phạm vi

| Rủi ro | Tín hiệu phát hiện | Cách xử lý |
|---|---|---|
| LLM hiểu sai đối tượng | Sai target trong tập test hoặc lệnh mơ hồ | Ưu tiên vùng chọn; bộ lệnh hữu hạn; preview và hỏi lại khi cần |
| JSON đúng nhưng nội dung sai | Số liệu hoặc ý chính lệch nguồn | Kiểm tra nguồn, schema và ngữ nghĩa; bước duyệt dàn ý |
| Chữ tiếng Việt tràn/khác khi xuất | Kết quả render khác editor | Cố định font, đo chữ sau khi font tải, kiểm tra output sớm |
| Hình AI không đồng nhất | Người chấm nhận ra lệch phong cách | Tái sử dụng asset; giới hạn phong cách; hình tham chiếu khi phù hợp |
| API chậm/gián đoạn/thay giá | Tăng lỗi hoặc chi phí thực | Adapter thay được, queue, trần chi phí, asset dự phòng |
| Khóa quá chặt khiến không sửa được | Nhiều yêu cầu bị từ chối | Nêu xung đột rõ; lựa chọn mở phạm vi; đo cả tỉ lệ từ chối |
| Nhóm làm editor quá rộng | Mốc tuần 3 không hoàn thành | Một template trước; bỏ công cụ vẽ tự do và raster mask |
| Đồ án thiếu chiều sâu | Chỉ có các màn hình gọi API | Ưu tiên validator, tập benchmark, ablation B/C và phân tích lỗi |

**Nếu chỉ có 8–10 tuần hoặc 1–2 người:** giữ 2 họ infographic, text/shape/image, sửa có target, khóa, version, một provider và PNG. Giữ đánh giá A/B/C ở quy mô nhỏ. Bỏ PDF, resize đa tỉ lệ, import file và raster editing. Không bỏ cơ chế bảo toàn vì đó là phần gắn trực tiếp với vấn đề nghiên cứu.

## 13. Sản phẩm bàn giao và tiêu chí hoàn tất

- Web demo với luồng tạo → sửa → lưu → khôi phục → xuất; mã nguồn và hướng dẫn chạy.
- Document schema, sơ đồ kiến trúc, database và API nội bộ.
- Bộ template/theme, module GPTi2 và text LLM adapter.
- Cơ chế patch/validator, xử lý xung đột và lịch sử phiên bản.
- Bộ brief/yêu cầu sửa tiếng Việt, rubric, script đo và dữ liệu kết quả đã loại thông tin riêng tư.
- Báo cáo thực nghiệm gồm cả ca thất bại, thời gian và chi phí; video demo dự phòng.

Hoàn tất khi người dùng tạo và sửa được các infographic trong phạm vi đã chốt, các ràng buộc khóa vượt qua kiểm thử, dữ liệu đã duyệt được giữ đúng, và kết quả thực nghiệm đủ trả lời ba câu hỏi nghiên cứu. Chỉ có giao diện đẹp hoặc gọi được API chưa đáp ứng tiêu chí.

## 14. Đoạn trình bày đề tài với giảng viên

> Nhóm em đề xuất hệ thống tạo và chỉnh sửa infographic tiếng Việt có cấu trúc. Hệ thống lưu riêng văn bản, biểu đồ, hình khối và minh họa, nên có thể sửa một thành phần mà vẫn kiểm soát những phần phải giữ nguyên. Mô hình ngôn ngữ giúp phân tích nội dung và đề xuất thao tác; GPTi2 Store được dùng để sinh hình minh họa. Phần nhóm tự xây dựng là biểu diễn tài liệu, thuật toán chỉnh sửa có ràng buộc, xử lý phiên bản và bộ đánh giá tiếng Việt. Nhóm sẽ so sánh với sửa toàn ảnh và với cách viết lại toàn bộ tài liệu để đo mức thay đổi ngoài ý muốn, độ đúng dữ liệu, thời gian và chi phí. Sau ba tuần, nhóm dự kiến trình diễn được một quy trình tạo, sửa cục bộ, khôi phục và xuất infographic.

## 15. Nguồn và mức độ xác minh

Tài liệu gốc: bản dán GPTi2 Store do người dùng cung cấp ngày 10/09/2026. Khảo sát web cùng ngày; các trang có thể thay đổi. Các nguồn dưới đây hỗ trợ mô tả khả năng sản phẩm/thư viện, không chứng minh các ngưỡng hiệu năng đề xuất đã đạt.

1. [GPTi2 Store — trang sản phẩm và tài liệu API](https://gpti2.store/): đọc được trang công khai, chưa kiểm chứng API có xác thực.
2. [Napkin — sản phẩm và chỉnh sửa visuals](https://www.napkin.ai/): dùng để xác định tính năng đã có trên thị trường.
3. [Piktochart AI Infographic Generator](https://piktochart.com/ai-infographic/): tạo và chỉnh sửa infographic.
4. [Fabric.js documentation](https://fabricjs.com/docs/): ứng viên thư viện editor, cần spike theo phiên bản được chọn.
5. [Vega-Lite](https://vega.github.io/vega-lite/): biểu đồ khai báo bằng JSON và ánh xạ dữ liệu.
6. [Google — Structured outputs](https://ai.google.dev/gemini-api/docs/structured-output): đầu ra theo schema và yêu cầu kiểm tra ngữ nghĩa ở ứng dụng.

Các quyết định kiến trúc, ngân sách, lịch và chỉ tiêu là đề xuất của bản proposal. Khả năng bảo đảm trong triển khai phải được chứng minh bằng code, test và thực nghiệm.
