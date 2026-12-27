# Kế hoạch P0–P3 · Chất lượng infographic trong Guided Studio

**Trạng thái** · Kế hoạch đề xuất, chưa triển khai. Mốc đối chứng là `fbb29a1` trên `feat/content-analysis-v2`. Đọc cùng [kết quả SC08](sc08-benchmark.md) và [đặc tả Design Planner](design-planner.md).

Mục tiêu là giúp người đọc hiểu đúng thông tin, tìm được ý chính và đọc được từng chi tiết trên thiết bị mục tiêu. Không chấm theo độ giống một ảnh mẫu. Mọi ngưỡng dưới đây là tiêu chí nghiệm thu đề xuất, chưa phải kết quả đã đo.

## 1. Các giới hạn giữ nguyên

- **Một lượt phân tích mới gửi đúng một request đến Gemini** khi đầu vào hợp lệ, chưa có bản lưu và dịch vụ đã cấu hình. Giữ model và cấu hình như nhau giữa hai mốc. Biên tập, ý định thiết kế và gợi ý đều nằm trong cùng JSON. Không thêm AI chấm điểm, sửa JSON, phân tích lại hoặc fallback tự động.
- Đầu vào không hợp lệ, dùng lại bản lưu, sửa nội dung, duyệt, đổi tỷ lệ, đổi layout/style, xem prompt, sinh ảnh từ bản duyệt và kiểm tra ảnh đều phát sinh **0 request phân tích**. Nếu Gemini lỗi, giữ bản cũ và báo lỗi. Phân tích lại là thao tác mới do người dùng chủ động thực hiện.
- Người dùng có quyền khóa layout, variant và style. Planner giải thích giới hạn, giữ lựa chọn và giữ nguyên chữ đã duyệt. Không tự thêm số liệu, cắt chữ, sửa trích dẫn hay tự sinh ảnh lại.
- Không thay đổi Quick, luồng cũ hoặc job đã lưu. Snapshot cũ thiếu trường mới vẫn mở, sửa và sinh được. Hướng dẫn mới chỉ áp dụng khi biên dịch prompt mới.
- **50đ/ảnh** là giá cuối đã gồm phụ phí prompt. GPT Image 2 Low, 2560 × 1440, 16:9, nền opaque, n=1. Nếu giá khác 50đ hoặc không xác nhận được tổng giá thì không gửi job. Không tự đổi model, kích thước hoặc cắt nội dung để hạ giá.
- Mặc định chạy ngoại tuyến. Ảnh thật chỉ chạy ở các mốc ghi rõ trong kế hoạch. Chi phí Gemini theo tài khoản riêng, không gộp vào tiền ảnh.

## 2. Luồng sau cải tiến

```text
Prompt / nguồn
  → Gemini một lượt → bản nháp + ý định + quan hệ + gợi ý
  → kiểm tra bằng code → người dùng sửa và duyệt
  → tính lại cấu trúc từ nội dung còn hiển thị
  → xếp hạng thiết kế → người dùng chọn hoặc giữ lựa chọn
  → lập cách trình bày từng nhóm → biên dịch và kiểm tra TEXT LABELS
  → model ảnh → đối chiếu chữ và thông tin quan trọng tại máy
  → ảnh + bản văn đã duyệt + cảnh báo nếu cần
```

Không tạo dịch vụ mới cho từng bước. Mở rộng `images`, `designplanner`, `layouts`, `promptpipeline` và giao diện Studio đang có.

## 3. Cách triển khai để khoanh vùng lỗi

- Mỗi ID là một thay đổi có thể kiểm tra riêng, ưu tiên một commit gồm thay đổi và test tương ứng. Đặt tên commit theo ID. Một nhánh cho mỗi phase nếu cần review riêng. P1 bắt đầu từ P0 đã đạt, P2 từ P1, P3 từ P2.
- Với mỗi task, chạy ca tái hiện trước, ghi kỳ vọng, sửa đúng một nhóm hành vi, chạy lại ca đó và bộ hồi quy liên quan. Ghi commit, lệnh, kết quả, tệp bằng chứng và chi phí. Không cập nhật ảnh hoặc JSON mong đợi chỉ để test xanh.
- Đầu mỗi phase lưu mốc Git và dữ liệu đầu vào. Cuối phase lưu diff so với mốc trước. Nếu hỏng, phát lại từ bước đầu tiên khác kỳ vọng rồi sửa hoặc revert commit liên quan trên nhánh làm việc.
- Lưu fixture tổng hợp và tiêu chí chấm trong Git. Để ảnh, prompt thực, kết quả OCR và biên lai đã bỏ thông tin nhạy cảm ở `output/quality/<run>/<case>/`. Không lưu khóa, URL có chữ ký hoặc dữ liệu người dùng vào báo cáo.
- Đường dẫn trong các bảng viết tắt từ `backend/internal/` và `frontend/src/features/generation/`. Các script, test và báo cáo chưa có trong SC08 là đầu việc dự kiến.

## 4. P0 · Thiết lập đối chứng và kiểm soát chi phí

**Câu hỏi cần trả lời** · Hiện tại người đọc hiểu đúng điều gì, vướng ở đâu và lỗi xuất hiện từ bước nào? P0 không thay đổi hành vi sản phẩm.

| ID | Việc cần làm | Kiểm tra để đóng task |
|---|---|---|
| P0.01 | Ghi lại commit, model, tham số, catalog, schema và phiên bản compiler. Phát lại bài SC08 bằng `images/planner_matrix_test.go`. | Chín prompt khớp mốc SC08, cùng khối chữ. Ghi riêng xếp hạng mặc định và lựa chọn khóa tay. Không gọi API. |
| P0.02 | Tạo 7 đề bài cố định bên dưới và phiếu đáp án. Bổ sung bộ biên ngoại tuyến. | Mỗi đề có mục đích, người đọc, ý bắt buộc, quan hệ cần giữ, lỗi nghiêm trọng và câu hỏi đọc hiểu. Không bắt buộc một layout duy nhất. |
| P0.03 | Tạo phiếu chấm 9 tiêu chí và mẫu ghi lỗi theo nhóm, nhãn, vùng ảnh. | Chấm thử một ảnh tốt và một ảnh có lỗi đã biết từ SC08. Hai lượt dùng cùng thang điểm. Ghi lý do cho từng điểm dưới 7. |
| P0.04 | Đếm request tại HTTP transport của Gemini, bổ sung test từ Studio đến worker và chặn gửi trùng khi nhấn hai lần. | Thành công, 503, timeout, JSON lỗi và câu trả lời bị cắt đều không tạo request thứ hai. Cache, edit, approve, plans và generate không phân tích lại. Đo cả hai request đồng thời cho cùng bản. |
| P0.05 | Lưu đầu vào, JSON AI, bản đã duyệt, profile, top 3, lựa chọn, lý do, contract, prompt worker và mã nhận diện từng bản. | Từ một ca lỗi tái hiện được các bước sau Gemini mà không gọi API. Phân biệt rõ draft gốc và nội dung đã biên tập. |
| P0.06 | Chuẩn hóa công cụ benchmark. Thêm chế độ chỉ tính giá, bảng kê job, khóa chống gửi trùng, giới hạn tổng và tiếp tục từ biên lai. | Dùng phản hồi giả để thử giá 49/50/51đ, phụ phí, bảng giá thiếu, timeout sau POST và chạy lại. Chỉ 50đ được gửi. Không gửi lại job chưa rõ trạng thái tính tiền. |
| P0.07 | Chạy bộ trước thay đổi A trên mốc SC08. Mỗi đề lấy bản hợp lệ đầu tiên, duyệt không chỉnh, chọn Top 1 tự động. | Tối đa 7 lượt phân tích và 7 ảnh mới, tối đa 350đ tiền ảnh. Ghi cả ca thất bại, không chọn lại kết quả đẹp hơn. Nếu bản nháp sai nghiêm trọng thì ghi lỗi và dừng trước lúc mua ảnh cho ca đó. |
| P0.08 | Chấm A, phân loại lỗi theo nguồn và chốt tập đối chứng chỉ đọc. | Có phiếu cho đủ 7 đề kể cả đề không sinh được. Tách lỗi nội dung, chọn thiết kế, dàn chữ, compiler và lỗi vẽ. Giữ nguyên mốc A trong các phase sau. |

**Điều kiện chuyển P1** · Có bằng chứng về số lần gọi, cơ chế chặn vượt giá, dữ liệu đối chứng và quy trình phát lại. Nếu provider bị chặn, vẫn làm được các task ngoại tuyến nhưng chưa công bố so sánh ảnh.

### 7 đề bài chính

Dùng tiếng Việt, mức Standard và tỷ lệ 16:9. Giữ nguyên chuỗi prompt, nguồn và cấu hình của mỗi đề qua hai mốc. Câu hỏi lập trước và không đưa đáp án vào prompt.

| Ca | Prompt | Điều cần truyền đạt | Câu hỏi cho người xem |
|---|---|---|---|
| C01 | Software Engineer | Vai trò, công việc, kỹ năng, công cụ, nơi làm việc và hướng phát triển khi đủ căn cứ. Phân biệt nghề với ngành học. | Kỹ sư làm gì và dùng công cụ nào để làm việc đó? |
| C02 | Ngành Công nghệ thông tin | Ngành học, kiến thức, kỹ năng, nghề đầu ra. Tránh cam kết lương và tuyển dụng. | Học gì và có thể làm nghề nào? |
| C03 | So sánh Frontend và Backend cho người mới học web | Hai phía cùng tiêu chí về nhiệm vụ, công nghệ và dữ liệu. | Cùng một thao tác đăng nhập, mỗi phía làm gì? |
| C04 | Dùng nguyên văn prompt trong [fixture quy trình](../../backend/internal/images/testdata/planner/workflow.json) | Đúng 5 giai đoạn, mỗi giai đoạn có hành động và kết quả. | Sau thiết kế là bước nào và tạo ra gì? |
| C05 | Giải thích vòng tuần hoàn nước cho học sinh | Bốc hơi, ngưng tụ, giáng thủy và đường nước quay lại. | Vì sao đây là một chu trình? |
| C06 | Giải thích các thành phần của hệ thống thương mại điện tử và cách chúng phối hợp khi đặt hàng | Phân biệt thành phần hệ thống với thứ tự xử lý. Không tự suy diễn kết nối. | Thành phần nào nhận đơn và liên hệ với thành phần nào? |
| C07 | Lộ trình học AI trong 6 tháng cho người đã biết Python | Mốc thời gian rõ, mục tiêu và sản phẩm thực hành, không bảo đảm việc làm. | Đến tháng thứ ba người học làm được gì? |

**Bộ biên không mua ảnh** · Chỉ có tiêu đề, nguồn rất ngắn, Source Only có dấu và số, so sánh thiếu một vế, danh sách xen kẽ mục có và không có mô tả, một nhóm rất dài, tiêu đề dài, chủ đề tiếng Anh, phiên bản HTML5/Python 3, số có đơn vị, dữ liệu thiếu mẫu số, người dùng xóa hoặc đảo nhóm, khung 9:16 và 1:1. Dùng thêm ca nguồn số liệu tổng hợp có đáp án chuẩn để kiểm tra cách thể hiện số liệu. Không suy rộng kết quả ảnh ngang sang ảnh dọc.

### Thang chấm dùng cho cả A và B

Chấm từng tiêu chí từ 0 đến 10. Mốc 0 là sai hoặc không sử dụng được, 5 là hiểu được sau khi đọc kỹ, 8 là rõ với lỗi nhỏ, 10 là hoàn thành đầy đủ nhiệm vụ đọc. Điểm chung bằng tổng điểm nhân trọng số chia 100. Chỉ ghi kết quả thực đo. Nếu thiếu phép đo, ghi chưa đánh giá và công bố độ bao phủ thay vì tự gán điểm.

| Tiêu chí | Trọng số | Bằng chứng cần ghi |
|---|---:|---|
| Chất lượng nội dung | 20% | Tỷ lệ ý bắt buộc đã có, số ý trùng, số mô tả không thêm thông tin. |
| Phân cấp thị giác | 15% | Sau khi nhìn 5 giây, người xem nêu được chủ đề và trọng tâm nào? Các bước ngang hàng được phép nổi bật như nhau. |
| Trực quan hóa | 15% | Vị trí, đường nối, chiều dài và nhóm có giúp trả lời câu hỏi không? Ghi ví dụ minh họa thừa hoặc quan hệ sai. |
| Bố cục | 10% | Căn hàng, khoảng cách, nhóm liên quan, tràn và cắt chữ. |
| Dễ đọc | 10% | Đọc tiêu đề, nhãn và mô tả ở khổ gốc, khung rộng 1280px và 390px. Ghi khi cần phóng to. |
| Mạch thông tin | 10% | Tìm điểm bắt đầu và bước kế tiếp, so sánh đúng cặp hoặc theo đúng chiều chu trình. |
| Nhất quán | 10% | Trong ảnh xét palette, chữ, icon, nét vẽ. Tính nhất quán giữa nhiều lần sinh được báo cáo riêng. |
| Khả năng tiếp cận | 5% | Tương phản, dấu hiệu ngoài màu, bản văn và đường truy cập bằng bàn phím. Tách phần ảnh khỏi giao diện. |
| Chính xác và tin cậy | 5% | So bản duyệt với nguồn và ảnh với bản duyệt. Kiểm số liệu, dấu, đơn vị, tên riêng, quan hệ và nội dung bịa. |

**Lỗi nghiêm trọng có quyền phủ quyết điểm trung bình.** Sai số hoặc đơn vị, đảo quan hệ, thiếu ý bắt buộc, bịa nguồn, thay đổi trích dẫn hay bỏ qua lựa chọn đã khóa đều phải được đánh dấu riêng. Chấm ẩn nhãn trước/sau nếu có thể, đổi bên trái/phải. Ghi rõ là đánh giá chuyên môn nếu chưa thử với người đọc thật.

## 5. P1 · Chất lượng nội dung và cách biểu diễn

**Câu hỏi cần trả lời** · Mỗi ý có giá trị gì và cách trình bày có giúp hiểu quan hệ giữa các ý không? P1 giữ nguyên một lượt Gemini. Không mua ảnh trong các task này.

| ID | Việc cần làm | Kiểm tra để đóng task |
|---|---|---|
| P1.01 | Viết ca kiểm thử cho bao phủ, trùng ý, phân biệt nghề với ngành, yêu cầu nhóm, bảo toàn đơn vị và nguồn. Dùng `images/content_editor_test.go` và fixture P0. | Ca tốt, ca thiếu ý và ca lặp có kết quả kiểm tra khác nhau. Phân biệt lỗi xác định được bằng code với đánh giá ý nghĩa phải đọc thủ công. |
| P1.02 | Chỉnh `images/content_editor.md` và mô tả schema. Chốt một mục tiêu cho người đọc, ưu tiên nhãn cụ thể, chỉ thêm mô tả nếu có ví dụ, điều kiện, kết quả hoặc thông tin mới. | C01 không biến thành giới thiệu ngành. C04 giữ 5 nhóm × 2 ý. Nguồn thưa không bị ép đủ nhóm. Brief, Standard và Detailed giữ cùng ý cốt lõi. |
| P1.03 | Mở rộng phản hồi hiện có một cách tối thiểu. Tận dụng `designIntent.structure`, `kind`, `priority`, `goal`. Chỉ thêm quan hệ ở cấp nhóm khi các trường sẵn có không phân biệt được, ví dụ các phần độc lập, cặp đối chiếu hay cấp bậc. | Schema có enum hữu hạn, trường mới có thể thiếu trong snapshot cũ, fallback an toàn. Không yêu cầu Gemini trả tọa độ, HTML hoặc prompt tạo ảnh. So số token, thời gian và tỷ lệ JSON hợp lệ với A. |
| P1.04 | Thêm kiểm tra sau phân tích bằng code. Phát hiện nhãn lặp nguyên văn, mô tả chỉ nhắc lại nhãn, thiếu đơn vị, trích dẫn sai và nhóm thiếu nội dung. | Chỉ cảnh báo lỗi biên tập chưa chắc chắn. Vi phạm nguồn và schema vẫn theo quy tắc chặn hiện có. Không tự viết lại bản duyệt. Test tiếng Việt có dấu, từ viết tắt và thuật ngữ buộc phải lặp. |
| P1.05 | Sửa luồng sau chỉnh sửa trong `images/selection_hints.go`, `studio_content.go`, `studio_dispatch.go` và `designplanner/planner.go`. So sánh phần còn hiển thị, loại gợi ý lỗi thời, tính lại quan hệ có chứng cứ. | Xóa, thêm, đổi loại, đảo nhóm và ẩn item không giữ quan hệ sai. Khi thiếu căn cứ, dùng nhóm độc lập. Đổi tỷ lệ hoặc chỉ duyệt nguyên bản giữ gợi ý phù hợp. Không tin candidate từ trình duyệt. |
| P1.06 | Bảo toàn ranh giới từng item đến lúc biên dịch. Hiện hướng dẫn ghép nhãn với mô tả chỉ áp dụng khi mọi item trong nhóm có mô tả. Dùng ánh xạ theo vị trí item còn hiển thị. | Nhóm ba mục với mô tả chỉ ở mục 2, rồi ẩn mục 1. Mỗi mô tả đi đúng nhãn, không ghép nhầm sang mục 3, không in mã nội bộ. |
| P1.07 | Ánh xạ quan hệ sang cách trình bày trong `designplanner`. Quyết định theo nội dung và layout được chọn. Ưu tiên biểu diễn đơn giản khi chưa đủ bằng chứng. | C03 đối chiếu hai phía trên cùng tiêu chí. C04 có hướng. C05 khép vòng. C06 phân biệt thành phần với luồng giao dịch. C07 giữ mốc thời gian. Không dùng mũi tên cho danh sách độc lập. |
| P1.08 | Lập phân cấp thị giác. Tách trọng tâm toàn trang, độ nổi của nhóm và vai trò hình minh họa. Cho phép các bước ngang hàng. | C01 có điểm nhấn phù hợp. C04 không ngụ ý một giai đoạn quan trọng gấp đôi. Không lặp cùng một minh họa ở hero và từng item khi không thêm thông tin. |
| P1.09 | Truyền chỉ dẫn qua `Plan.Contract` và `promptpipeline/guided.go`. Tách cách bố trí khỏi chữ được phép in. | Bản duyệt cố định giữ nguyên nội dung, thứ tự và dấu. Không rò nguồn, lời giải thích của Gemini, câu lệnh hay ID. Thử Source Only, dấu ngoặc, nội dung giống chỉ dẫn, snapshot cũ và job đã xếp hàng. |
| P1.10 | Hiển thị cảnh báo biên tập tại `ContentReview.tsx`, lý do chọn bố cục tại `DesignPlanner.tsx`. Dùng mã lý do do server tính, thông báo Việt/Anh. | Người dùng tìm được đúng nhóm cần sửa, vẫn duyệt được cảnh báo mềm, lựa chọn tay không bị ghi đè. Thử trên desktop và mobile. |
| P1.11 | Chạy một lượt Gemini cho mỗi đề B với phiên bản biên tập mới, sau đó cố định 7 bản này cho P2 và P3. So với A theo phiếu nội dung trước khi xem ảnh. | Mỗi đề tối đa một request cho lượt B. Công bố số đề hợp lệ, ý thiếu, ý trùng và lỗi nguồn. Không lặp request để chọn bản đẹp. Nếu phải đổi schema hoặc prompt sau mốc này, ghi phiên bản mới và chi phí text riêng. |

**Điều kiện chuyển P2** · Không làm mất ý bắt buộc ở các bản đạt, không có vi phạm nguồn, không thêm lượt phân tích cho các bước sau. Chạy lại bản duyệt A qua planner mới để phát hiện lỗi mới độc lập với thay đổi nội dung B. Giữ riêng các ca không đạt để sửa và kiểm tra lại.

### Ví dụ nghiệm thu cách biểu diễn

| Đầu vào | Hướng trình bày | Điều cấm suy diễn |
|---|---|---|
| Kỹ năng gồm 6 ý song song | Nhóm icon có nhãn hoặc danh sách ngắn | Không xếp hạng hay đánh số ngụ ý thứ tự. |
| Chuỗi 5 bước có hành động và đầu ra | Một trục có hướng, mỗi bước chứa hai vai trò | Không thêm bước quay về đầu nếu nguồn không mô tả chu kỳ. |
| Hai lựa chọn có ba tiêu chí chung | Hai cột căn hàng theo tiêu chí | Không tự điền dữ liệu còn thiếu. |
| Tỷ lệ có giá trị và mẫu số | Chỉ biểu diễn tỷ lệ khi số liệu hợp lệ và có thể kiểm chứng | Không dùng độ dài hoặc diện tích do model vẽ làm bằng chứng định lượng. Ưu tiên bảng số rõ ràng khi chưa có bộ dựng biểu đồ chính xác. |

## 6. P2 · Khả năng đọc, tương thích và nhất quán

**Câu hỏi cần trả lời** · Có thể giữ ngôn ngữ thiết kế trong khi thay đổi lượng chữ, hình dạng khung và quan hệ giữa các ý không? Dùng lại draft A/B. Không gọi Gemini ở P2.

| ID | Việc cần làm | Kiểm tra để đóng task |
|---|---|---|
| P2.01 | Lập bảng độ phủ 21 layout và 22 style. Ghi layout có Guided Structure, style có Guided Identity, trình bày mặc định, tham chiếu sai và cặp chưa có bằng chứng. | Kiểm tra đủ 462 cặp. Tại SC08 có 3 layout và 3 style có đặc tả riêng. Không đồng nhất recipe mặc định với recipe bị thiếu. |
| P2.02 | Trong `designplanner/readability.go`, ước lượng chỗ trống từng vùng theo hàng/cột, tỷ lệ, hero, tiêu đề, icon, khoảng cách và số dòng. Giữ cách tính ký tự cũ làm đối chứng khi thiếu metadata. | Hai mẫu cùng 700 ký tự nhưng phân bố khác nhau phải nhận cảnh báo đúng vùng. Thử lưới, trục và tỏa nhánh ở 16:9, 9:16, 1:1. Không gọi đây là số đo font thật. |
| P2.03 | Hiệu chỉnh Comfortable, Balanced, Tight, Overloaded trên ảnh cũ đã chấm trước. Tách ảnh dùng chỉnh ngưỡng khỏi ảnh dùng đánh giá. | Báo số cảnh báo đúng, báo nhầm và bỏ sót. Không nghiệm thu chỉ vì số cảnh báo giảm. Chữ dài ở nhóm nào thì UI chỉ đúng nhóm đó. |
| P2.04 | Tách tương thích cố hữu của cặp layout/style khỏi mức phù hợp theo quan hệ, mật độ và tỷ lệ. Kiểm tra các ngoại lệ Bento Grid, Hub & Spoke khi nội dung có thứ tự bắt buộc. | Cùng cặp có thể hợp với tổng quan và kém hợp với quy trình. Không trừ hai lần cho cùng lỗi mật độ. Neutral giữ nguyên khi thiếu dữ liệu. Chỉ gán Weak/Conflict nếu có lý do và ca kiểm chứng. |
| P2.05 | Kiểm tra xếp hạng và gợi ý Best For bằng các ca đổi từng biến. Chưa đổi trọng số nếu dữ liệu không cho thấy lỗi. | Đo Top 1 phù hợp và Top 3 có ít nhất một phương án đúng theo quan hệ đã ghi ở P0. Khóa layout, style, cả hai, không chọn style và đổi variant đều được thử. Không âm thầm dùng mặc định khác. |
| P2.06 | Chọn tối đa 3 layout chưa có đặc tả Guided riêng dựa vào lỗi P0. Ưu tiên đối chiếu, chu trình và quan hệ thành phần. Sửa mỗi file Markdown bằng một commit nhỏ nếu cần. | Recipe chỉ định hướng đọc, nhóm và quy tắc co giãn. Kiểm tra hai mật độ và ba tỷ lệ cho từng layout. Không ép số nhóm cố định hoặc tạo chú thích mới. |
| P2.07 | Chọn tối đa 3 style có tần suất dùng cao hoặc có lỗi, ưu tiên Subway Map nếu tiếp tục đứng đầu. Chuẩn hóa màu, chữ, icon, độ sâu và phần có thể điều chỉnh. | Cùng style qua hai layout giữ nhận diện. Kiểm tra màu nền/chữ và chỉ dẫn mâu thuẫn. Không ghi đè màu người dùng đã chọn. Không tuyên bố cả 22 style đã được kiểm chứng. |
| P2.08 | Rà soát các recipe còn lại theo lô nhỏ, mỗi lô tối đa 3 file cùng loại. Chỉ thêm quy tắc đặc thù khi fallback có lỗi hoặc thiếu hướng dẫn cần thiết. | Mỗi file có trạng thái giữ mặc định, đã chỉnh, cần kiểm chứng ảnh hoặc đã kiểm chứng. Chạy loader, test compile và bảng 462 cặp sau mỗi lô. Việc kiểm thử code không đồng nghĩa đã mua ảnh từng cặp. |
| P2.09 | Phát lại toàn bộ A và B không mua ảnh, xem diff Top 3, cảnh báo, sơ đồ nhóm và prompt. Khóa phiên bản B dùng cho ảnh. | Chạy 7 đề × 462 cặp × 3 tỷ lệ ở mức code, đủ 9.702 trường hợp cho mỗi tập 7 draft hợp lệ. Tách test lựa chọn tay khỏi test xếp hạng. Không mất nội dung, không thay lựa chọn và không lỗi compiler không giải thích được. |
| P2.10 | Sinh bộ ảnh B cho 7 đề bằng cấu hình tự động giống A trên các draft B đã duyệt. Ghi nhận trường hợp Top 1 thay đổi. | Tối đa 7 ảnh, 350đ. Không gọi lại Gemini. Có prompt thực, thông số, giá cuối và ảnh gốc. Nếu cặp B đã có ảnh cùng toàn bộ đầu vào và cấu hình, tái dùng và đánh dấu rõ. |

**Điều kiện chuyển P3** · Có báo cáo lựa chọn tự động và ảnh B theo từng đề. Khi ảnh không đạt, giữ nguyên mẫu, ghi lỗi và đối chiếu bằng phát lại. Không âm thầm mua thêm ảnh. P3.01–P3.04 có thể chuẩn bị trên ảnh A và SC08 ngay khi dữ liệu sẵn sàng.

## 7. P3 · Kiểm tra đầu ra và khả năng tiếp cận

**Câu hỏi cần trả lời** · Ảnh thực tế giữ đúng phần chữ nào, đọc được ở đâu và có cách tiếp cận thay thế không? P3 dùng lại ảnh có sẵn, không gọi thêm model sinh nội dung hay API thị giác.

| ID | Việc cần làm | Kiểm tra để đóng task |
|---|---|---|
| P3.01 | Xác định bản văn chuẩn từ đúng phiên bản đã duyệt lúc gửi job. Liên kết ảnh với phiên bản, ngôn ngữ và nhóm đang hiển thị. | Sửa dự án sau khi tạo ảnh không làm đổi bản văn của ảnh cũ. Không xuất item ẩn, nguồn thô hoặc ghi chú nội bộ. Thiếu dữ liệu thì báo chưa thể kiểm tra. |
| P3.02 | Thử OCR cục bộ hỗ trợ Việt/Anh trên mẫu đúng, mẫu sai dấu đã biết và vài mẫu chữ cách điệu. Ghi tọa độ, độ tin cậy và thời gian. | Tách lỗi nhận diện của OCR khỏi lỗi in trên ảnh bằng đối chiếu thủ công. Không gửi ảnh ra dịch vụ khác. Nếu chưa có OCR phù hợp thì vẫn có phiếu soát thủ công và trạng thái chưa kiểm tra. |
| P3.03 | So sánh theo nhóm và theo cụm từ. Chuẩn hóa Unicode NFC, ngắt dòng và khoảng trắng. Kiểm riêng số, đơn vị, tên và dấu tiếng Việt. | Bắt được đổi 15% thành 51%, mất dấu, thiếu nhãn và lặp mục trong fixture. Thứ tự OCR đi qua các cột khác nhau không tự động thành lỗi nội dung. Không dùng so khớp mờ để bỏ qua sai số. |
| P3.04 | Đo khả năng đọc trên bản gốc, khung 1280px và 390px. Ước lượng tỷ lệ tương phản trên nền phẳng, đánh dấu nền phức tạp để xem tay. | Phân biệt cần phóng to với lỗi chữ thật. Dùng 4,5:1 và 3:1 làm ngưỡng tham khảo cho chữ thông thường và chữ lớn khi xác định được kích thước. Không công bố đạt WCAG cho cả ảnh chỉ từ phép đo này. |
| P3.05 | Tạo báo cáo ngoại tuyến theo ảnh. Phân loại lỗi chắc chắn, nghi ngờ cần xem lại và chưa đo được. | Có thể mở ảnh, nhóm và chữ gốc cùng lúc. Không có OCR hoặc OCR lỗi không được coi là ảnh đạt. Báo rõ tỷ lệ phát hiện và báo nhầm trên mẫu có đáp án. |
| P3.06 | Tại `GeneratedResult.tsx`, cung cấp bản văn theo thứ tự đọc, mô tả ngắn và thao tác sao chép. Dùng lại nội dung đã duyệt. | Kiểm tra bàn phím, trình đọc màn hình, chữ Việt, phóng to, mobile và quyền xem đúng dự án. Mô tả thay thế không chứa nhận định chưa xác minh về ảnh. |
| P3.07 | Chỉ đưa cảnh báo OCR vào Studio sau khi đánh giá độ tin cậy trên bộ mẫu. Tách khỏi luồng sinh ảnh, có timeout và công tắc tắt. | Hiển thị rõ vùng nghi ngờ và bản văn chuẩn. OCR lỗi không làm job ảnh thất bại. Không tự regen, không phát sinh request Gemini. Nếu tỷ lệ báo nhầm chưa chấp nhận được, giữ OCR ở công cụ QA ngoại tuyến. |
| P3.08 | Chạy E2E từ nhập prompt, duyệt, chỉnh sửa, khóa thiết kế đến tải ảnh, kiểm tra bản văn và mở lại lịch sử. | Dùng provider giả lập cho E2E thường quy, PostgreSQL test cô lập, desktop và mobile. Kiểm tra phiên bản cũ, Source Only, Quick, tắt style, lỗi provider, cache và cách ly hai tài khoản. |
| P3.09 | Chấm A/B bằng phiếu đã khóa ở P0. Tạo gallery, bảng chi phí và danh sách lỗi ưu tiên. | Có 7 hàng kết quả kể cả ca lỗi, ảnh trước/sau, prompt thực, điểm từng tiêu chí, lý do, lựa chọn Top 1 và giới hạn kết luận. Không bỏ ca B kém hơn. |

**Điều kiện kết thúc** · Tách lỗi chặn phát hành khỏi lỗi thẩm mỹ. Không kết luận đã cải thiện nếu chỉ giảm số cảnh báo. Chỉ xem xét bật kiểm tra tự động khi có dữ liệu xác nhận đáng tin. Không bắt buộc OCR để người dùng tải ảnh.

## 8. Ngân sách và cách so sánh

| Bộ | Mục tiêu | Lượt phân tích mới tối đa | Ảnh mới tối đa | Tiền ảnh tối đa |
|---|---|---:|---:|---:|
| SC08 | Phát lại 9 cặp và tái dùng 18 ảnh | 0 | 0 | 0đ |
| A · P0 | 7 đề, bản hiện tại, Top 1 | 7 | 7 | 350đ |
| B · P1/P2 | 7 đề giống A, nội dung và thiết kế mới, Top 1 | 7 ở P1, 0 ở P2 | 7 | 350đ |
| P3 | Chấm lại A/B, OCR tại máy và E2E giả lập | 0 | 0 | 0đ |
| **Tổng mặc định** | **7 cặp toàn luồng** | **14** | **14** | **700đ** |

Mỗi lượt phân tích của từng phiên bản chỉ gửi một request. Hai phiên bản dùng hai draft độc lập để đo thay đổi toàn luồng. Nếu dùng lại dữ liệu đã có đúng commit, đầu vào và cấu hình, ghi rõ phần tiết kiệm. Không cộng ảnh đã mua từ trước. Không tự chuyển ngân sách còn dư sang thử nghiệm khác.

### Chỉ chạy khi cần tách nguyên nhân, mặc định tắt

- **C · Giữ nguyên chữ và thiết kế đã chọn**. Đưa bản duyệt A cùng layout, variant và style của A qua planner và compiler mới. So với A để tìm tác động của hướng dẫn trình bày. Không đánh giá khả năng chọn Top 1 bằng phép thử này. Chỉ mua ảnh khi prompt khác, tối đa 7 ảnh, thêm 350đ.
- **D · Kiểm tra tính lặp lại**. Chọn một ảnh B làm mẫu và sinh thêm hai lần cùng cấu hình, sau đó giữ cùng layout/style trên hai chủ đề khác đã có draft phù hợp. Tối đa 4 ảnh, thêm 200đ. Đo riêng độ ổn định giữa các lần sinh và giữa các chủ đề. Nếu chạy toàn bộ A+B+C+D, trần là 25 ảnh, 1.250đ. Cả C và D dùng lại draft, không thêm request phân tích.
- **Không đồng nhất các phép thử**. A/B đo trải nghiệm toàn luồng. Khi muốn đo riêng khả năng xếp hạng, phát lại cùng draft trước/sau và so Top 1/Top 3 theo danh sách quan hệ chấp nhận được. Một ảnh mỗi ô và seed không cố định chưa đủ chứng minh ưu thế thống kê.

### Quy tắc thanh toán

1. Trước mỗi POST, xác nhận giá VND, model, chất lượng, kích thước, phần token miễn phí và tổng phí. Không xác minh được thì dừng ca đó.
2. Ghi nhận ý định gửi trước khi gọi provider. Tạo khóa chống gửi trùng theo bộ, phiên bản, mã đề, lần lặp có chủ đích và prompt. Cấp ngân sách đồng bộ nếu chạy song song.
3. Nếu timeout sau khi gửi, truy vấn job cũ hoặc đối soát biên lai. Chỉ mở lượt thay thế sau khi xác nhận job trước không bị tính tiền và có quyết định chạy lại. Không tự động mua lại.
4. Khi giá trả về khác dự kiến, dừng các job còn lại và ghi số thực tế. Tổng ngân sách tính cả những job có thể đã tính tiền nhưng chưa đối soát.

## 9. Tiêu chí quyết định sau vòng đầu

| Loại kiểm tra | Mức đề xuất |
|---|---|
| Điều kiện bắt buộc | Không gọi AI phân tích lần hai, không vượt trần giá, không thay chữ đã duyệt trong prompt, không lộ nguồn hay bỏ qua lựa chọn tay. |
| Chất lượng ngữ nghĩa | Không có lỗi nghiêm trọng chưa xử lý trong các ảnh dùng để công bố đạt. Tất cả ca lỗi vẫn xuất hiện trên báo cáo. |
| Xếp hạng | Mục tiêu Top 1 đúng quan hệ ít nhất 6/7, Top 3 có phương án phù hợp 7/7 trên đề đủ dữ liệu. Nếu thiếu dữ liệu ghi rõ mẫu số. |
| Trải nghiệm | Mục tiêu ít nhất 5/7 cặp B được ưu tiên theo phiếu chấm và điểm trung bình tăng ít nhất 0,5/10. Không giảm chất lượng nguồn, số liệu hay khả năng đọc để đổi lấy tính thẩm mỹ. |
| Độ tin cậy | Nếu chỉ có đánh giá chuyên môn, báo rõ chưa có nghiên cứu người dùng. Mục tiêu chưa đạt dẫn đến task sửa đúng bước, không chọn lại ảnh để đạt chỉ tiêu. |

### Khi ảnh chưa đạt, kiểm tra theo thứ tự

| Dấu hiệu | Mở bằng chứng nào trước | Nhóm task |
|---|---|---|
| Ý sai hoặc thiếu trước lúc duyệt | Prompt gốc, nguồn và JSON Gemini | P1.01–P1.04 |
| Đổi nội dung nhưng đề xuất vẫn cũ | Draft trước/sau, nhóm hiển thị và profile | P1.05 |
| Nhãn ghép sai mô tả hoặc sai chiều quan hệ | Danh sách item, ánh xạ nhóm và contract | P1.06–P1.09 |
| Chọn sai layout hoặc style | Top 3 cùng các thành phần điểm và các khóa tay | P2.04–P2.05 |
| Chữ chật, minh họa lấn nội dung | Ước lượng theo vùng, recipe và khung xem | P2.02–P2.03, P2.06–P2.08 |
| Prompt đúng, ảnh thiếu hoặc sai chữ | Ảnh gốc, bản duyệt theo phiên bản, OCR và soát tay | P3.01–P3.05 |
| Tính phí lặp hoặc gọi thêm Gemini | Nhật ký HTTP đã ẩn bí mật, mã job và lần gửi | P0.04–P0.06 |

## 10. Kiểm thử và bàn giao

Các lệnh hiện có để bắt đầu từ thư mục gốc. Test tích hợp dùng cơ sở dữ liệu kiểm thử riêng. E2E yêu cầu Next.js, API và PostgreSQL test với provider mock, theo [spec hiện tại](../../frontend/tests/generation/content-v2-live.spec.ts).

```powershell
go -C backend test ./internal/images -run 'TestContentEditorSingleCall|TestExportPlannerMatrix|TestGuidedCopyAcrossDesigns' -count=1
go -C backend test ./internal/designplanner ./internal/layouts ./internal/promptpipeline ./internal/images -count=1
Push-Location frontend
node node_modules/typescript/bin/tsc --noEmit
node node_modules/vitest/vitest.mjs run src/features/generation --reporter=dot
Pop-Location
```

Mỗi phase bàn giao bảng trạng thái, commit có thể quay lại, test đã chạy, lỗi còn mở và chi phí thực. Báo cáo cuối có liên kết đến ảnh gốc, bản văn, prompt đã lọc, kết quả so sánh, bảng giá và phần giới hạn. Đối với tác vụ không gọi API, ghi rõ 0 lượt gọi thay vì bỏ trống.
