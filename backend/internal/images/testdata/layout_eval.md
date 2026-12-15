# Đánh giá Gemini Suggestion

Chạy từ thư mục `backend`. Dataset `internal/images/testdata/layout_eval.tsv` có 63 tình huống giả lập, 3 cho mỗi layout, gồm 42 câu tiếng Việt và 21 câu tiếng Anh. Có 15 tình huống cần variant, bao phủ 12 variant. Các nhãn do người xây dựng bộ test đề xuất theo Markdown. Một số câu có mô tả trực quan rõ ràng, đặc biệt ở dense-modules. Bộ này chủ yếu đo mức độ tuân thủ trên ví dụ điển hình. Chưa đại diện cho phân bố prompt thực tế, văn bản dài hay nội dung URL.

## Kiểm tra offline

```powershell
go test ./internal/images -run 'Test(LayoutDataset|LayoutScores|ScoreLocalizedKinds)$' -v
```

## Chạy có dùng quota

Hai bài đánh giá thủ công (live và replay) cần cờ build `layout_eval`. Các bài kiểm tra dataset và cách tính điểm vẫn chạy mặc định trong CI.

Đặt GEMINI_API_KEY qua môi trường hoặc backend/.env. GEMINI_MODEL tùy chọn. Các lệnh dưới tạo file mới và từ chối ghi đè. Chỉ gửi prompt và locale cho hàm reviewLayout của ứng dụng. Không gửi đáp án, không cần database, không tạo ảnh. Mỗi lượt có timeout 15 giây. Lỗi xác thực, quota, HTTP 400/404 hoặc ba thất bại liên tiếp sẽ dừng bài chạy và giữ kết quả một phần. So sánh Planned với số Trials trước khi diễn giải. Cờ -timeout áp dụng cho toàn bộ tiến trình Go.

Chạy thử 6 câu, mỗi câu 2 lần, tối đa 12 lượt:

```powershell
go test -tags layout_eval ./internal/images -run '^TestLiveLayout$' -v -count=1 -timeout 6m -args '-live-layout=linear-progression-1,linear-progression-2,binary-comparison-2,hub-spoke-3,structural-breakdown-2,dense-modules-3' '-layout-runs=2' '-layout-report=../../../.tmp/gemini-layout-trial.json'
```

Dùng đường dẫn mới nếu đã có báo cáo. Đường dẫn tương đối tính từ backend/internal/images. Tạo thư mục .tmp ở gốc repo nếu chưa có. Để chạy đủ 63 câu một lần:

```powershell
go test -tags layout_eval ./internal/images -run '^TestLiveLayout$' -v -count=1 -timeout 20m -args '-live-layout=all' '-layout-report=../../../.tmp/gemini-layout-full.json'
```

Chấm lại ngoại tuyến từ file đã lưu:

```powershell
go test -tags layout_eval ./internal/images -run '^TestReplayLayout$' -v -count=1 -args '-replay-layout=../../../.tmp/gemini-layout-trial.json'
```

## Cách đọc Score

- PreferredTop1 / Attempts đo layout ưu tiên ở vị trí đầu. AcceptedTop1 và AcceptedTop3 chấp nhận thêm Alternative trong TSV. Mẫu số gồm cả lượt thất bại.
- CorrectPair / VariantCases đo đúng cả layout ưu tiên và variant ở vị trí đầu. CorrectPair / PreferredLayoutWithVariant đo riêng độ chính xác variant khi chọn đúng layout cha.
- StablePairs / RepeatedCases đo số câu có cùng cặp đứng đầu ở mọi lần lặp đã chạy và không có fallback. Cặp ổn định vẫn có thể sai.
- Fallback / Attempts đo tỉ lệ hàm Gemini trả về không hợp lệ, chưa đánh giá thuật toán từ khóa phía frontend. MedianMS và P95MS đo thời gian gọi và kiểm tra kết quả, kể cả lượt thất bại. P95 dùng nearest rank.
- KindIsLayoutID / Valid phát hiện kind trùng nguyên văn một ID catalog. Chỉ số này không đánh giá mức độ chính xác ngữ nghĩa.
- Mẫu số 0 nghĩa là chưa có dữ liệu.

## Chấm nội dung

Trên bản sao báo cáo, đọc Case.Prompt và Actual của từng lượt hợp lệ. Thêm trường Review vào từng phần tử Trials đã đọc, điền đủ ba giá trị boolean. Ví dụ:

```json
"Review": {"TopicCorrect": true, "StructureCorrect": false, "SummaryFaithful": true}
```

TopicCorrect yêu cầu đúng đối tượng và trọng tâm so với Topic. StructureCorrect yêu cầu kind mô tả đúng quan hệ Kind bằng ngôn ngữ yêu cầu, không dùng ID kỹ thuật. SummaryFaithful yêu cầu giữ ý chính, không bịa dữ kiện hoặc đảo quan hệ. Cho phép lược chi tiết phụ. Chạy replay và chia từng chỉ số cho Reviewed. Replay in điểm mới ra terminal, giữ nguyên file. Nếu dùng làm số liệu đồ án, nên có người chấm độc lập đối chiếu các ca còn tranh luận.

## Lần thử ngày 14/12/2026

Gemini 3.1 Flash Lite, 6 câu như lệnh trên, 2 lần mỗi câu. PreferredTop1, AcceptedTop1 và AcceptedTop3 đều 12/12. Đúng cặp 10/10 lượt có variant. 6/6 câu ổn định. Fallback 0/12. Trung vị 1724 ms, P95 4078 ms. Cả 12 lượt trả kind là ID catalog. Đây là kết quả thử trên 5 layout và 5 variant, chưa phải điểm toàn bộ dataset.

## Đánh giá sau khi tách dạng nội dung khỏi layout

KindLocalized / Valid đo tỉ lệ phản hồi có nhãn cụ thể trong bảng dịch của locale yêu cầu. Nhãn dự phòng chung không được tính. KindMatchesReference / Valid đo tỉ lệ khớp đúng nhãn dịch của Kind trong TSV. Dùng Attempts thay cho Valid để tính cả lỗi gọi API. Hai chỉ số này đo đầu ra sau bước chuẩn hóa ở backend. Khi chạy lại báo cáo cũ, các trường điểm lưu sẵn không thay đổi, hãy đọc kết quả replay.

Ngày 14/12/2026, cùng 6 prompt và 2 lượt mỗi prompt với Gemini 3.1 Flash Lite:

| Phiên bản | Hợp lệ | Nhãn cụ thể đúng locale | Khớp Kind | Kind là ID layout | Top 1 ưu tiên |
| --- | --- | --- | --- | --- | --- |
| Ban đầu | 12/12 | 0/12 | 0/12 | 12/12 | 12/12 |
| Phân loại riêng | 10/12 | 9/10 | 7/10 | 0/10 | 10/12 |
| Làm rõ hướng dẫn | 11/12 | 11/11 | 9/11 | 0/11 | 11/12 |

Lượt giữa có hai timeout. Lượt cuối có một HTTP 503 cho linear-progression-2. Cả hai lượt dense-modules-3 trả Categorized collection thay vì Detailed reference guide, dù chọn đúng layout và variant. Các prompt này đã dùng để tinh chỉnh hướng dẫn, cần bộ kiểm thử độc lập khi đánh giá khả năng tổng quát.
