# ĐỀ CƯƠNG ĐỒ ÁN TỐT NGHIỆP

## Tên đề tài

**Nghiên cứu và xây dựng Web AI Agent hỗ trợ sinh và chỉnh sửa Infographic có cấu trúc**

Tên tiếng Anh đề xuất:

**Research and Development of a Web-based AI Agent for Structured Infographic Generation and Editing**

---

## 1. Tổng quan đề tài

### 1.1. Bối cảnh và lý do chọn đề tài

Infographic là hình thức trình bày thông tin kết hợp giữa văn bản, biểu đồ, biểu tượng và hình minh họa. Việc thiết kế một infographic có chất lượng thường yêu cầu người dùng có kỹ năng về bố cục, màu sắc, typography và sử dụng các phần mềm thiết kế chuyên dụng.

Các mô hình sinh ảnh hiện nay cho phép tạo nhanh một hình ảnh từ mô tả bằng ngôn ngữ tự nhiên. Tuy nhiên, khi áp dụng trực tiếp cho infographic, phương pháp sinh toàn bộ thiết kế thành một ảnh phẳng còn tồn tại các hạn chế:

- Chữ trong ảnh có thể bị sai chính tả, méo hoặc khó đọc.
- Biểu đồ do AI sinh ra không bảo đảm phản ánh chính xác dữ liệu.
- Các thành phần trong ảnh không tồn tại dưới dạng layer độc lập.
- Khi chỉnh sửa một chi tiết, mô hình có thể làm thay đổi các vùng khác.
- Người dùng khó tiếp tục chỉnh sửa bằng thao tác kéo, thả, đổi màu hoặc thay nội dung.

Đề tài đề xuất xây dựng một Web AI Agent hỗ trợ tạo infographic theo hướng **có cấu trúc và có thể chỉnh sửa**. Thay vì giao toàn bộ thiết kế cho mô hình sinh ảnh, AI Agent sẽ phân tích yêu cầu, lập kế hoạch và lựa chọn các công cụ phù hợp để tạo từng thành phần. Văn bản, biểu đồ, hình khối và hình minh họa được quản lý thành các layer riêng trên Canvas.

Trong hệ thống, dịch vụ GPTi2 Store được sử dụng như một công cụ chuyên biệt để sinh background, illustration, sticker nền trong suốt và hỗ trợ chỉnh sửa vùng ảnh raster. Việc điều phối, quản lý trạng thái tài liệu, xử lý layer, bảo toàn vùng ảnh không chỉnh sửa và kiểm soát chi phí được thực hiện bởi hệ thống của đề tài.

### 1.2. Bài toán cần giải quyết

Đề tài tập trung giải quyết ba bài toán chính:

1. Làm thế nào chuyển một yêu cầu bằng ngôn ngữ tự nhiên thành một infographic có bố cục và các layer chỉnh sửa được?
2. Làm thế nào để AI Agent lựa chọn đúng công cụ, chẳng hạn sửa text layer, thay đổi chart layer, sinh sticker hoặc chỉnh sửa một vùng ảnh raster?
3. Làm thế nào hạn chế sự thay đổi ngoài vùng người dùng lựa chọn khi API sinh ảnh không cung cấp tham số mask trực tiếp?

### 1.3. Câu hỏi nghiên cứu

**RQ1.** Biểu diễn infographic dưới dạng tài liệu có cấu trúc ảnh hưởng như thế nào đến khả năng chỉnh sửa và độ chính xác nội dung so với phương pháp sinh toàn bộ infographic thành một ảnh phẳng?

**RQ2.** Phương pháp crop ảnh kết hợp mask compositing có thể giảm mức độ thay đổi ngoài vùng lựa chọn như thế nào so với phương pháp chỉnh sửa toàn bộ ảnh bằng mô hình sinh ảnh?

**RQ3.** AI Agent có thể phân loại ý định và lựa chọn đúng công cụ chỉnh sửa trong bao nhiêu phần trăm yêu cầu của người dùng?

---

## 2. Mục tiêu đề tài

### 2.1. Mục tiêu tổng quát

Xây dựng một web application có AI Agent hỗ trợ người dùng tạo, chỉnh sửa và xuất bản infographic bằng ngôn ngữ tự nhiên kết hợp với thao tác trực tiếp trên Canvas.

### 2.2. Mục tiêu cụ thể

- Xây dựng AI Agent có khả năng đọc trạng thái tài liệu, phân tích ý định và lựa chọn công cụ phù hợp.
- Sinh một bản mô tả infographic có cấu trúc từ yêu cầu của người dùng.
- Quản lý text, chart, shape, sticker và raster image dưới dạng các layer độc lập.
- Cho phép chỉnh sửa layer bằng ngôn ngữ tự nhiên hoặc thao tác trực tiếp.
- Tích hợp GPTi2 Store để sinh hình minh họa, sticker trong suốt và chỉnh sửa vùng ảnh.
- Xây dựng flow chỉnh sửa raster bằng crop, mask và compositing nhằm giữ nguyên vùng nằm ngoài lựa chọn.
- Hỗ trợ lịch sử phiên bản, undo/redo và xem trước kết quả AI trước khi áp dụng.
- Xây dựng cơ chế xử lý job bất đồng bộ, idempotency, retry và kiểm soát chi phí.
- Triển khai hệ thống thành một web application có thể truy cập qua Internet.
- Đánh giá hệ thống bằng các chỉ số kỹ thuật và thử nghiệm người dùng.

---

## 3. Đối tượng và phạm vi nghiên cứu

### 3.1. Đối tượng nghiên cứu

- AI Agent sử dụng mô hình ngôn ngữ và cơ chế gọi công cụ có cấu trúc.
- Phương pháp biểu diễn infographic dưới dạng document và layer.
- Kỹ thuật xử lý ảnh cục bộ bằng crop, mask và alpha compositing.
- Kỹ thuật tích hợp API sinh ảnh bất đồng bộ.
- Giao diện chỉnh sửa đồ họa trên nền tảng web.

### 3.2. Phạm vi chức năng

Phiên bản đồ án tập trung vào:

- Tạo infographic dọc theo một số tỷ lệ định trước như 3:4 và 2:3.
- Tạo nội dung từ prompt tiếng Việt.
- Quản lý các layer: text, shape, chart, sticker và raster image.
- Sinh illustration, background và sticker qua GPTi2 Store.
- Chỉnh sửa text, màu sắc, vị trí, kích thước và loại biểu đồ.
- Chỉnh sửa một vùng raster bằng bounding box hoặc brush mask.
- Undo/redo, version history và preview trước khi áp dụng kết quả AI.
- Xuất infographic thành PNG và PDF.

### 3.3. Ngoài phạm vi phiên bản đồ án

- Huấn luyện mô hình sinh ảnh từ đầu.
- Hệ thống thiết kế thay thế đầy đủ các sản phẩm thương mại như Canva hoặc Figma.
- Cộng tác thời gian thực giữa nhiều người dùng.
- Tự động tách chính xác mọi vật thể nằm trong ảnh raster thành layer.
- Thanh toán thật và hệ thống thương mại hoàn chỉnh.
- Ứng dụng chỉnh sửa chuyên biệt cho màn hình điện thoại.

---

## 4. Điểm mới và đóng góp dự kiến

### 4.1. Đóng góp về giải pháp

- Đề xuất kiến trúc infographic theo hướng layer-first, trong đó AI sinh cấu trúc và tài nguyên thay vì sinh toàn bộ sản phẩm thành một ảnh phẳng.
- Xây dựng AI Agent lựa chọn giữa thao tác deterministic và thao tác sinh ảnh tùy theo loại đối tượng được chọn.
- Xây dựng flow chỉnh sửa raster theo phương pháp crop có ngữ cảnh kết hợp mask compositing.
- Thiết kế cơ chế versioning để ngăn kết quả AI bất đồng bộ ghi đè lên phiên bản tài liệu mới hơn.

### 4.2. Đóng góp về thực nghiệm

Đề tài tiến hành so sánh các phương pháp:

1. Chỉnh sửa toàn bộ ảnh bằng prompt và ảnh tham chiếu.
2. Chỉnh sửa riêng vùng crop.
3. Chỉnh sửa vùng crop kết hợp mask compositing.
4. Chỉnh sửa trực tiếp trên layer có cấu trúc khi đối tượng là text hoặc chart.

Kết quả được đánh giá theo độ chính xác, mức thay đổi ngoài vùng chọn, thời gian xử lý, chi phí và mức hài lòng của người dùng.

---

## 5. Mô hình AI Agent đề xuất

### 5.1. Vai trò của AI Agent

AI Agent là thành phần điều phối trung tâm, có nhiệm vụ:

1. Tiếp nhận mục tiêu bằng ngôn ngữ tự nhiên.
2. Quan sát trạng thái tài liệu và các layer đang được chọn.
3. Phân loại ý định của người dùng.
4. Lập kế hoạch một hoặc nhiều bước.
5. Lựa chọn và gọi công cụ phù hợp.
6. Nhận kết quả công cụ và quyết định bước tiếp theo.
7. Trả kết quả hoặc yêu cầu người dùng xác nhận khi cần thiết.

GPTi2 Store không phải bản thân Agent mà là một trong các công cụ sinh ảnh do Agent sử dụng.

### 5.2. Các nhóm ý định

- `CREATE_DOCUMENT`: tạo infographic mới.
- `UPDATE_LAYER`: sửa layer đang chọn.
- `ADD_GENERATED_ASSET`: sinh và thêm illustration hoặc sticker.
- `EDIT_RASTER_REGION`: chỉnh sửa vùng ảnh raster.
- `CHANGE_THEME`: thay đổi font, bảng màu hoặc phong cách.
- `UNDO_REDO`: hoàn tác hoặc khôi phục thao tác.
- `EXPORT_DOCUMENT`: xuất bản thiết kế.
- `ASK_FOR_INFORMATION`: hỏi lại khi thiếu dữ liệu quan trọng.

### 5.3. Bộ công cụ của Agent

Agent được phép thao tác thông qua các tool có schema rõ ràng:

- `get_document_state`
- `create_document_from_spec`
- `add_text_layer`
- `update_text_layer`
- `add_chart_layer`
- `update_chart_layer`
- `change_theme`
- `generate_background`
- `generate_transparent_sticker`
- `edit_raster_region`
- `estimate_generation_cost`
- `create_document_version`
- `undo`
- `redo`
- `export_document`

Agent không được truy cập trực tiếp cơ sở dữ liệu hoặc tự ý gọi API bên thứ ba. Mọi tool call đều được Backend xác thực quyền, tham số, quota và phiên bản tài liệu trước khi thực thi.

### 5.4. Nguyên tắc hoạt động

- Nếu đối tượng là text, chart hoặc shape layer, Agent sử dụng công cụ chỉnh sửa trực tiếp và không gọi image API.
- Nếu người dùng cần illustration hoặc sticker mới, Agent gọi GPTi2 Store.
- Nếu người dùng chọn một vùng raster, Agent gọi flow crop và mask compositing.
- Nếu thiếu dữ liệu quan trọng, Agent hỏi lại thay vì tự tạo số liệu.
- Nếu thao tác tốn chi phí cao, Agent hiển thị chi phí ước tính trước khi thực hiện.
- Giới hạn số tool call và số lần sinh ảnh trong mỗi yêu cầu để tránh vòng lặp và phát sinh chi phí ngoài dự kiến.

### 5.5. Ví dụ hoạt động

Yêu cầu:

> Đổi biểu đồ tròn đang chọn thành biểu đồ cột, giữ nguyên dữ liệu và đổi sang màu xanh.

Agent đọc trạng thái và phát hiện layer đang chọn có kiểu `chart`. Agent gọi:

```json
{
  "tool": "update_chart_layer",
  "arguments": {
    "layer_id": "chart_01",
    "chart_type": "bar",
    "primary_color": "#2563EB",
    "preserve_data": true
  }
}
```

Thao tác được thực hiện trực tiếp trên layer, không mất chi phí sinh ảnh và không làm thay đổi các thành phần khác.

---

## 6. Phương pháp tạo infographic có cấu trúc

### 6.1. Sinh Document Specification

Từ yêu cầu của người dùng, Agent tạo một document specification dạng JSON:

```json
{
  "title": "5 lợi ích của trí tuệ nhân tạo",
  "aspect_ratio": "3:4",
  "theme": {
    "style": "modern flat",
    "primary_color": "#2563EB",
    "font_family": "Be Vietnam Pro"
  },
  "sections": [
    {
      "heading": "Tự động hóa",
      "description": "Giảm các thao tác lặp lại",
      "illustration_prompt": "automation flat vector icon"
    }
  ]
}
```

Backend kiểm tra schema, sau đó tạo các layer tương ứng trên Canvas.

### 6.2. Phân chia trách nhiệm

| Thành phần | Phương pháp tạo |
|---|---|
| Tiêu đề và nội dung | Text layer do ứng dụng render |
| Biểu đồ | Chart layer dựng từ dữ liệu |
| Hình khối và đường nối | Shape layer |
| Icon và sticker | GPTi2 transparent image hoặc thư viện icon |
| Background và illustration | GPTi2 image generation |

Cách tiếp cận này giúp văn bản đúng chính tả, dữ liệu biểu đồ chính xác và các thành phần có thể chỉnh sửa độc lập.

---

## 7. Phương pháp chỉnh sửa

### 7.1. Chỉnh sửa layer có cấu trúc

Khi người dùng chọn text, chart, shape hoặc sticker, frontend gửi `selected_layer_id` cùng yêu cầu. Agent chọn tool tương ứng để cập nhật thuộc tính của layer.

Ví dụ:

- “Đổi tiêu đề thành Doanh thu năm 2026” → cập nhật text layer.
- “Đổi biểu đồ tròn thành biểu đồ cột” → cập nhật chart layer.
- “Chuyển toàn bộ thiết kế sang màu xanh lá” → cập nhật theme và các layer liên quan.
- “Di chuyển icon sang bên phải” → cập nhật vị trí layer.

### 7.2. Chỉnh sửa vùng ảnh raster

Đối với background hoặc illustration raster, hệ thống sử dụng quy trình:

1. Người dùng chọn vùng bằng bounding box hoặc brush.
2. Frontend gửi asset ID, document version, vùng chọn chuẩn hóa và mask.
3. Backend lấy ảnh gốc độ phân giải đầy đủ từ object storage.
4. Backend chuyển tọa độ chuẩn hóa sang pixel ảnh nguồn.
5. Hệ thống crop vùng cần sửa và mở rộng thêm padding ngữ cảnh.
6. Worker gửi crop cùng instruction tới GPTi2 Store qua endpoint edit bất đồng bộ.
7. Worker polling trạng thái job và tải kết quả ngay khi hoàn thành.
8. Kết quả được căn chỉnh về kích thước crop ban đầu.
9. Backend ghép patch mới vào ảnh gốc bằng alpha mask có feather ở biên.
10. Một preview version được tạo để người dùng so sánh trước và sau.
11. Người dùng chọn áp dụng, thử lại hoặc hủy bỏ.

Công thức compositing:

```text
Result = Original × (1 - Mask) + GeneratedPatch × Mask
```

Phương pháp này bảo toàn các pixel nằm ngoài mask, dù mô hình sinh ảnh có thay đổi những phần khác trong ảnh crop.

### 7.3. Quản lý xung đột phiên bản

Mỗi job chỉnh sửa lưu `base_document_version`. Khi job hoàn thành, backend kiểm tra document hiện tại:

- Nếu version không thay đổi, kết quả có thể được áp dụng.
- Nếu document đã có chỉnh sửa mới, kết quả được giữ dưới dạng một nhánh preview và không tự động ghi đè.

---

## 8. Kiến trúc hệ thống

### 8.1. Kiến trúc tổng quát

```text
React + Fabric.js
        |
        | HTTPS / SSE
        v
Go API Server
   |        |         |
   |        |         +--> Object Storage
   |        +------------> PostgreSQL
   +---------------------> Durable Job Queue
                                |
                                v
                           Go AI Worker
                                |
                                v
                         GPTi2 Store API
```

### 8.2. Frontend

- React và TypeScript.
- Fabric.js để quản lý Canvas và layer.
- Zustand để quản lý trạng thái giao diện.
- Giao diện chat kết hợp toolbar và layer panel.
- SSE để nhận tiến độ job từ server.
- Canvas hiển thị có thể zoom nhưng lưu tọa độ ở dạng chuẩn hóa.

### 8.3. Backend API

- Golang với Gin hoặc framework HTTP tương đương.
- Xác thực và phân quyền người dùng.
- Quản lý document, layer, version và asset.
- Context Builder cung cấp trạng thái cần thiết cho Agent.
- Tool Registry và Tool Executor thực thi lời gọi có cấu trúc.
- Kiểm tra quota, chi phí, idempotency và version conflict.

### 8.4. AI Worker

- Xử lý các job tạo và chỉnh sửa ảnh ngoài request HTTP chính.
- Gọi GPTi2 Store bằng idempotency key được lưu bền vững.
- Polling trạng thái theo khoảng thời gian và `Retry-After`.
- Tải ảnh kết quả về object storage trước khi URL hết hạn.
- Thực hiện crop, resize, mask compositing và tạo preview.
- Khôi phục các job chưa hoàn thành sau khi server khởi động lại.

### 8.5. Lưu trữ

- PostgreSQL lưu metadata, document, layer, version, job và usage ledger.
- Object storage tương thích S3 lưu ảnh gốc, mask, patch, preview và file export.
- Không phụ thuộc vào local filesystem để hệ thống có thể mở rộng nhiều instance.

---

## 9. Thiết kế dữ liệu chính

### 9.1. Các bảng dự kiến

- `users`: thông tin người dùng.
- `documents`: thông tin chung của infographic.
- `document_versions`: các phiên bản bất biến của tài liệu.
- `layers`: metadata và thuộc tính từng layer.
- `assets`: thông tin file ảnh trong object storage.
- `generation_jobs`: trạng thái các job AI.
- `provider_requests`: request, idempotency key và phản hồi từ nhà cung cấp.
- `credit_ledger`: lịch sử reserve, commit và release credit.
- `usage_events`: thời gian, token, giá và loại thao tác.
- `export_jobs`: trạng thái xuất PNG/PDF.

### 9.2. Trạng thái job

```text
created → queued → running → succeeded
                           ↘ failed
                           ↘ expired
                           ↘ cancelled
```

Mỗi thao tác của người dùng có một `operation_id` duy nhất. Idempotency key của GPTi2 được tạo một lần, lưu trong database và được tái sử dụng cho mọi lần retry của cùng thao tác.

---

## 10. Tích hợp GPTi2 Store

### 10.1. Các chức năng sử dụng

- `POST /v1/images/jobs`: sinh ảnh bất đồng bộ.
- `POST /v1/images/jobs/edits`: chỉnh sửa ảnh bất đồng bộ.
- `GET /v1/images/jobs/{id}`: kiểm tra trạng thái.
- `GET /v1/models`: kiểm tra khả năng model.
- `GET /v1/pricing`: lấy bảng giá và giới hạn hiện tại.

### 10.2. Nguyên tắc tích hợp

- API key chỉ được lưu tại backend.
- Dùng job async cho high quality và các ảnh có thời gian xử lý dài.
- Tái sử dụng idempotency key khi retry.
- Tải kết quả về object storage ngay sau khi job hoàn thành.
- Kiểm tra định dạng, kích thước pixel và dung lượng file trước khi upload.
- Tuân thủ giới hạn số ảnh tham chiếu, RPM và số job đồng thời.
- Giá được lấy định kỳ từ pricing endpoint thay vì hard-code.
- Xây dựng `ImageProvider` interface để có thể thay đổi nhà cung cấp trong tương lai.

---

## 11. Yêu cầu phi chức năng

### 11.1. Hiệu năng

- Các thao tác layer thông thường phản hồi trong thời gian mục tiêu dưới 500 ms.
- Tạo job AI trả về ngay cho client mà không giữ HTTP request trong thời gian dài.
- Preview canvas sử dụng tài nguyên có độ phân giải phù hợp; file độ phân giải cao chỉ tạo khi export.

### 11.2. Tin cậy

- Job không bị mất khi API server hoặc client mất kết nối.
- Có retry với exponential backoff và jitter.
- Tôn trọng `Retry-After` từ nhà cung cấp.
- Có cơ chế reconciliation cho job đang ở trạng thái chưa kết thúc.
- Backup database và cấu hình lifecycle cho object storage.

### 11.3. Bảo mật

- Xác thực người dùng và kiểm tra quyền sở hữu document.
- Không gửi API key GPTi2 xuống frontend.
- Giới hạn loại file, dung lượng và kích thước pixel upload.
- Dùng signed URL có thời hạn cho tài nguyên riêng tư.
- Thiết lập CORS, CSP, rate limiting và quota theo người dùng.
- Không cho phép backend tải ảnh tùy ý từ URL không tin cậy.

### 11.4. Quan sát hệ thống

- Structured logging gắn với user ID, operation ID và provider job ID.
- Theo dõi tỷ lệ thành công, latency, chi phí và số lần retry.
- Cảnh báo khi số dư GPTi2 thấp hoặc tỷ lệ lỗi tăng cao.

---

## 12. Phương pháp đánh giá

### 12.1. Bộ dữ liệu thử nghiệm

Xây dựng tập yêu cầu gồm các nhóm:

- Tạo infographic từ chủ đề.
- Sửa text và typography.
- Thay đổi biểu đồ.
- Thêm hoặc thay sticker.
- Xóa hoặc thay thế vùng raster.
- Thay đổi theme và bố cục.

Mỗi nhóm có nhiều mức độ phức tạp và sử dụng cả tiếng Việt lẫn một số yêu cầu tiếng Anh.

### 12.2. Chỉ số đánh giá Agent

- Intent Classification Accuracy.
- Tool Selection Accuracy.
- Task Completion Rate.
- Số tool call trung bình cho mỗi yêu cầu.
- Tỷ lệ yêu cầu phải hỏi lại.
- Chi phí trung bình cho mỗi tác vụ.

### 12.3. Chỉ số đánh giá chỉnh sửa raster

- Outside-mask Pixel Change Rate.
- Mức độ tuân thủ instruction qua đánh giá người dùng hoặc mô hình đánh giá.
- Seam Quality tại biên mask.
- Thời gian hoàn thành.
- Tỷ lệ người dùng chấp nhận kết quả ở lần đầu.

Với phương pháp mask compositing, kỳ vọng Outside-mask Pixel Change Rate bằng 0 do vùng ngoài mask được sao chép trực tiếp từ ảnh gốc.

### 12.4. Đánh giá người dùng

Thử nghiệm với một nhóm người dùng thực hiện các nhiệm vụ thiết kế định trước. Thu thập:

- Thời gian hoàn thành tác vụ.
- Số lần thao tác lại.
- Tỷ lệ hoàn thành thành công.
- Điểm dễ sử dụng theo thang Likert.
- Nhận xét về khả năng kiểm soát kết quả AI.

---

## 13. Công nghệ dự kiến

| Thành phần | Công nghệ |
|---|---|
| Frontend | React, TypeScript, Fabric.js, Zustand |
| Backend API | Golang, Gin |
| AI Agent | Text LLM hỗ trợ structured output/tool calling |
| Image generation | GPTi2 Store API |
| Database | PostgreSQL |
| Queue | PostgreSQL job queue cho MVP; có thể mở rộng bằng Redis |
| Object storage | S3-compatible storage |
| Realtime progress | Server-Sent Events |
| Deployment | Supabase PostgreSQL/Storage, HTTPS, CI/CD và host FE/Go |
| Monitoring | Structured logs, metrics và error tracking |

Các thư viện và phiên bản cụ thể sẽ được cố định trong lockfile để tránh thay đổi API trong quá trình phát triển.

---

## 14. Kế hoạch thực hiện trong 15 tuần

### Giai đoạn 1 — Phân tích và thiết kế, tuần 1–2

- Khảo sát các phương pháp sinh và chỉnh sửa infographic.
- Chuẩn hóa yêu cầu và câu hỏi nghiên cứu.
- Thiết kế kiến trúc, database và document schema.
- Xây dựng bộ dữ liệu yêu cầu dùng cho đánh giá.

### Giai đoạn 2 — Document editor, tuần 3–5

- Xây dựng React Canvas.
- Quản lý text, shape, chart và sticker layer.
- Lưu và tải document.
- Undo/redo và version history cơ bản.

### Giai đoạn 3 — AI Agent, tuần 6–8

- Xây dựng Context Builder và Intent Router.
- Định nghĩa tool schema.
- Tích hợp text LLM cho structured tool calling.
- Tạo document specification từ prompt.
- Kiểm thử độ chính xác chọn tool.

### Giai đoạn 4 — GPTi2 và job system, tuần 9–10

- Tích hợp generation, edit và transparent image.
- Xây dựng durable job worker.
- Idempotency, retry, polling và lưu asset.
- Theo dõi chi phí và giới hạn sử dụng.

### Giai đoạn 5 — Local editing, tuần 11–12

- Bounding box và brush mask.
- Chuyển đổi tọa độ canvas sang pixel nguồn.
- Crop có padding và mask compositing.
- Preview, accept, reject và version conflict.

### Giai đoạn 6 — Đánh giá và triển khai, tuần 13–15

- Hoàn thiện export PNG/PDF.
- Unit test, integration test và end-to-end test.
- Chạy thực nghiệm so sánh các flow chỉnh sửa.
- Triển khai staging/production.
- Tổng hợp kết quả và hoàn thiện báo cáo.

---

## 15. Sản phẩm bàn giao dự kiến

- Một web application đã triển khai và có thể truy cập qua Internet.
- Source code frontend, backend API và worker.
- AI Agent có khả năng chọn và gọi các công cụ chỉnh sửa.
- Trình chỉnh sửa infographic theo layer.
- Module tích hợp GPTi2 Store bất đồng bộ.
- Module crop, mask và compositing cho chỉnh sửa raster.
- Database schema và tài liệu API nội bộ.
- Bộ test và bộ dữ liệu đánh giá.
- Báo cáo kết quả thực nghiệm.
- Tài liệu cài đặt, vận hành và hướng dẫn sử dụng.

---

## 16. Rủi ro và phương án xử lý

| Rủi ro | Ảnh hưởng | Phương án xử lý |
|---|---|---|
| GPTi2 không hỗ trợ mask trực tiếp | Khó giới hạn vùng AI sửa | Crop riêng và composite kết quả bằng mask tại backend |
| Mô hình sinh chữ sai | Infographic khó đọc | Render toàn bộ nội dung chính bằng text layer |
| AI tạo biểu đồ sai dữ liệu | Sai thông tin | Dựng chart từ dữ liệu có cấu trúc, không dùng ảnh AI |
| API timeout hoặc mất kết nối | Job thất bại hoặc bị thất lạc | Durable queue, async job, polling và reconciliation |
| Retry làm trừ tiền nhiều lần | Tăng chi phí | Lưu và tái sử dụng idempotency key |
| Kết quả cũ ghi đè chỉnh sửa mới | Mất dữ liệu người dùng | Kiểm tra base document version trước khi áp dụng |
| Một nhà cung cấp bị gián đoạn | Hệ thống không sinh được ảnh | ImageProvider abstraction và circuit breaker |
| Phạm vi quá lớn trong 15 tuần | Không hoàn thành sản phẩm | Chốt MVP, loại collaboration và payment khỏi phạm vi |

---

## 17. Kết luận

Đề tài hướng tới xây dựng một công cụ thiết kế infographic có khả năng kết hợp ưu điểm của mô hình sinh ảnh và trình chỉnh sửa có cấu trúc. AI Agent đóng vai trò hiểu mục tiêu, quan sát trạng thái tài liệu và điều phối các công cụ. GPTi2 Store chịu trách nhiệm cho các tác vụ hình ảnh phù hợp, trong khi text, chart, layout, versioning và local compositing được kiểm soát bởi ứng dụng.

Giải pháp layer-first giúp tăng độ chính xác, khả năng chỉnh sửa và tính kiểm soát so với phương pháp sinh toàn bộ infographic thành ảnh phẳng. Flow crop kết hợp mask compositing tạo ra một hướng giải quyết khả thi cho chỉnh sửa raster cục bộ dù API không cung cấp mask trực tiếp. Bên cạnh sản phẩm web hoàn chỉnh, đề tài còn cung cấp kết quả thực nghiệm để đánh giá hiệu quả của các phương pháp đã đề xuất.

---

## Phần trình bày ngắn với giảng viên

> Em muốn xây dựng một Web AI Agent chuyên hỗ trợ tạo và chỉnh sửa infographic. Điểm khác với việc gọi API sinh ảnh thông thường là hệ thống không tạo toàn bộ infographic thành một ảnh phẳng. Agent sẽ phân tích yêu cầu và tạo tài liệu gồm các layer text, biểu đồ, shape và hình minh họa. Những thao tác có thể thực hiện chính xác như sửa chữ hoặc đổi loại biểu đồ sẽ được xử lý trực tiếp trên layer; GPTi2 chỉ được sử dụng cho background, illustration, sticker và chỉnh sửa vùng raster. Với chỉnh sửa cục bộ, do GPTi2 không hỗ trợ mask trực tiếp, em đề xuất crop vùng có ngữ cảnh, cho AI sửa rồi composite kết quả bằng mask để bảo toàn vùng ngoài lựa chọn. Phần nghiên cứu của đề tài sẽ so sánh flow sửa toàn ảnh, sửa crop và crop kết hợp mask theo độ chính xác, mức thay đổi ngoài vùng chọn, thời gian và chi phí.
