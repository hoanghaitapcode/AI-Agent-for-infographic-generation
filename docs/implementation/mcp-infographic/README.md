# InfoCraft MCP · Từ yêu cầu trong chat đến infographic chỉnh sửa được

[Bản bàn giao MCP-00 đến MCP-06](HANDOFF.md) tổng hợp chức năng, cách chạy thử, kết quả và phần còn thiếu.

## Mốc demo

Người dùng gửi tiêu đề và các ý chính trong chat. Agent gọi `create_infographic` một lần, nhận đường dẫn riêng tư và gửi lại cho người dùng. Khi mở link bằng tài khoản InfoCraft tương ứng, người dùng thấy tiêu đề và từng ý độc lập, có thể sửa chữ, di chuyển khung, lưu và xuất PNG trên web.

**Phạm vi đã triển khai trong backend** gồm tạo dự án, lập kế hoạch bố cục bằng Gemini hoặc quy tắc, lưu artifact và các lớp, tạo job ảnh và trả link Layers. Worker sinh ảnh bất đồng bộ. MCP-03 đã kiểm tra ảnh GPTi2 thật sau khi job hoàn tất. MCP-04 phụ trách tab đã mở lúc job đang chạy.

## Chia việc cho nhóm 4 người

Ước lượng theo ngày công, giả định mỗi thành viên phụ trách một phần. Các mã dưới đây dùng để chia ticket và đặt tên PR.

| Mã | Phụ trách | Ưu tiên, công | Việc cần bàn giao | Điều kiện nghiệm thu |
|---|---|---|---|---|
| MCP-00 | Chung | P0 · đã nghiệm thu backend | Tool mới, xác thực, lưu lớp, job, link, chống tạo trùng | Test SDK qua HTTP và PostgreSQL đạt với ảnh fixture |
| MCP-01 | TV1 · MCP và backend | P0 · đã nghiệm thu trên môi trường riêng tại máy | Kết nối client chat, cấu hình origin web và Bearer thử nghiệm, xác nhận cách agent chọn tool | Từ chat chưa có projectId, agent trả đúng editorUrl, hai lần gửi lại cùng key chỉ có một project và một job |
| MCP-02 | TV2 · Gemini | P0 · đã thử Gemini thật | Từ nội dung đề xuất thứ tự, bố cục và mô tả ảnh. Kiểm tra JSON và dùng bố cục theo quy tắc khi lỗi | Mỗi ý xuất hiện một lần, giữ số và đơn vị, bản kế hoạch đã chọn được lưu để retry nhất quán |
| MCP-03 | TV3 · GPTi2 và worker | P0 · đã thử GPTi2 thật | Sinh minh họa từ brief của Gemini, đồng bộ tỷ lệ với canvas | Ảnh đọc sách vừa khung, không có chữ vẽ sẵn. Test lỗi 504 kiểm tra bản chữ và số lần gọi provider |
| MCP-04 | TV4 · Editor | P0 · đã kiểm tra cục bộ | Mở link khi chưa login, quay lại đúng artifact, hiển thị trạng thái và đồng bộ khi ảnh đến | Tab sạch nhận ảnh mới. Tab đang sửa giữ bản nháp, có hành động chọn ảnh từ lịch sử. Xuất PNG đúng bản vừa lưu |
| MCP-05 | TV1 + TV4 | P1 · đã kiểm tra cục bộ | Kiểm thử hai tài khoản, mất kết nối, mở link sớm, kéo khung trên mobile và dark mode | Chat trả đúng link, chủ sở hữu giữ bản nháp và xuất PNG, tài khoản thứ hai nhận 404 |
| MCP-06 | TV2 + TV3 | P1 · đã chạy 10 mẫu cục bộ | Chạy bộ 10 đầu vào Việt/Anh đã chốt, ghi thời gian và chi phí thật | [Kết quả benchmark và phần chi phí chưa đối soát](HANDOFF.md#3-kết-quả-nghiệm-thu-đã-có) |

**Bước tiếp theo.** Dùng [lệnh kiểm tra staging](HANDOFF.md#kiểm-tra-staging-bằng-cli) để nghiệm thu endpoint HTTPS, quyền giữa hai tài khoản và khả năng tải ảnh của worker. Phần đăng nhập web, kéo khung và xuất PNG được kiểm tra riêng trên thiết bị mục tiêu.

## Hợp đồng công khai

Endpoint Streamable HTTP tại `/api/mcp`. Job ảnh của thiết kế mới dùng nguồn tính phí của app. Các tool hiện có để tạo ảnh trong dự án và tra cứu job vẫn hoạt động.

### Chọn bố cục và đầu ra trong chat

1. Với yêu cầu như “Tạo ảnh về chuyện Cô bé quàng khăn đỏ”, agent hỏi “Bạn muốn nhận (1) ảnh PNG hoàn chỉnh hay (2) mở Canvas Editor để kéo thả và sửa chữ?” rồi chờ trả lời. Câu hỏi nằm trong trường `question` của `suggest_infographic_layouts`. Khi prompt đã chỉ rõ đầu ra cho thiết kế này, agent dùng lựa chọn đó ngay.
2. Agent gửi `output` cùng `userOutputChoice` trích từ câu trả lời của người dùng, ví dụ `output: "editor"` và `userOutputChoice: "2"`. Chỉ gửi `output` sẽ nhận lại câu hỏi chọn cách xuất. Để đề xuất bố cục, gửi thêm `title`, `content` và yêu cầu gốc trong `prompt`. Chỉ gửi `preferredLayout` khi người dùng đã chỉ định bố cục. Chế độ PNG dùng danh mục Studio. Editor có bố cục dọc và hai cột.
3. Người dùng chọn bố cục, ví dụ “Dùng Khung truyện”. Agent gọi `create_infographic` với `layout: "comic-strip"`, `output: "png"`, lựa chọn xuất ảnh đã xác nhận trong `userOutputChoice` và một `idempotencyKey` ổn định. Nếu chỉ chọn bố cục, tool trả `output_choice_required` trước khi tạo project hoặc job. Gửi `variantId` nếu có biến thể đã chọn. Nếu người dùng có yêu cầu về phong cách, màu hoặc minh họa, gửi chúng trong trường tùy chọn `prompt` (tối đa 600 ký tự).
4. Với `output: "png"`, backend gửi bố cục, tiêu đề, các ý và chỉ dẫn hình ảnh qua luồng sinh ảnh thông thường. Provider tạo cả chữ lẫn minh họa trong một ảnh. Agent dùng `get_infographic_png` với `jobId` để nhận ảnh. Khi dùng HTTP, tải tại `downloadPath` với token MCP của chủ sở hữu. Backend giữ nguyên file khi provider trả PNG và chuyển sang PNG khi provider trả JPEG.
5. Với `output: "editor"`, backend dựng các lớp chữ theo bố cục đã chọn, chỉ gửi yêu cầu sinh minh họa rồi trả `editorUrl`. Khi người dùng đổi chế độ tạo, dùng khóa mới và xác nhận lượt tạo mới. Gửi lại cùng nội dung, bố cục, chế độ và khóa trả job cũ.

Các job đã tạo với lớp chữ vẫn có thể xuất bản lưu bằng `get_infographic_png` hoặc xuất từ Editor.

### Chỉnh ảnh và xem lại phiên bản trong chat

Trong chat mới, người dùng có thể gửi file và nói “sửa ảnh này”. Agent gọi `match_infographic_version` với SHA-256 tính từ file gốc hoặc nội dung file dạng base64. Backend xác định tài khoản từ token MCP và tìm trong các project của tài khoản đó. Nếu biết project hoặc artifact, agent gửi thêm ID tương ứng để thu hẹp phạm vi.

Khi một phiên bản khớp chính xác, tool trả `projectId`, `artifactId` và `sourceVersionId` để agent sửa tiếp trong đúng artifact. Khi nhiều phiên bản khớp, agent đưa tên project, tên artifact và số phiên bản để người dùng chọn. Nếu không khớp hoặc client chỉ cung cấp ảnh xem trước, agent hỏi lại trước khi chỉnh. Tool cũng nhận diện các PNG do MCP xuất sau migration `00023`. Với PNG xuất từ Editor, phiên bản nguồn là ảnh minh họa dùng để dựng PNG đó.

1. Sau khi trả ảnh, agent giữ `projectId`, `artifactId` và `versionId` từ `get_infographic_png` hoặc `get_infographic_job`. Khi người dùng nói “Đổi nền ảnh này sang xanh”, agent gọi `edit_infographic` với hai ID của thiết kế, `sourceVersionId` của ảnh nguồn, `prompt` chỉnh sửa và `idempotencyKey` mới cho lượt sửa. Gửi lại cùng lượt sửa thì dùng lại khóa.
2. `edit_infographic` dùng phí nền tảng và tạo job trong cùng artifact. Khi job thành công, `get_infographic_png` trả ảnh và `versionId` mới. Với ảnh PNG hoàn chỉnh, provider sửa trực tiếp ảnh chứa cả chữ và minh họa. Với Canvas Editor, ảnh nguồn là phần minh họa và các lớp chữ vẫn chỉnh trong Editor.
3. Khi người dùng muốn xem hoặc chỉnh từ bản cũ, agent gọi `list_infographic_versions` với `projectId` và `artifactId`. Danh sách trả số phiên bản, `versionId`, `parentVersionId` và đường dẫn ảnh yêu cầu token. Ví dụ chọn v1 để sửa tiếp sẽ tạo v3 từ v1 và vẫn giữ v2 trong lịch sử. Để đổi ảnh đang hiển thị trong tài liệu, chọn phiên bản cũ và dùng **Áp dụng vào tài liệu** trong Studio.

### Tạo trực tiếp từ client cũ

Client hiện có vẫn có thể gọi `create_infographic` mà bỏ qua `output`.

```json
{
  "title": "Thử thách đọc sách trong 7 ngày",
  "content": ["Mỗi ngày đọc 15 phút", "Ghi lại 1 ý chính", "Ngày thứ 7 chia sẻ với nhóm"],
  "layout": "stacked",
  "idempotencyKey": "demo-reading-001"
}
```

- `title` từ 1 đến 80 ký tự. `content` gồm 1–4 dòng độc lập, mỗi ý 1–90 ký tự. Agent cần hỏi lại khi nội dung vượt giới hạn hoặc cần bỏ dữ kiện.
- Bỏ qua `layout` hoặc dùng `auto` để hệ thống chọn bố cục. Chỉ định `stacked` cho danh sách dọc hoặc `columns` cho hai cột. Một ý luôn chiếm một cột rộng.
- `idempotencyKey` do client hoặc agent tạo, 1–200 byte, dùng lại khi gửi lại cùng yêu cầu. Đổi key khi người dùng muốn tạo bản mới. Chủ sở hữu lấy từ Bearer.
- Phản hồi mẫu bên dưới dùng ID minh họa. Khi dùng Editor, agent gửi nguyên `editorUrl` và báo nếu ảnh đang xử lý. Link yêu cầu đăng nhập web đúng tài khoản. `assetPath` của job tải riêng ảnh minh họa. Tool `get_infographic_png` xuất cả chữ và ảnh.

```json
{
  "projectId": "11cb03c5-ff60-41af-b398-d7d99c3f518a",
  "artifactId": "cfa4f328-61eb-4353-8640-3093c474e791",
  "jobId": "0334b2a3-aa63-49a2-9392-02e0602a30a1",
  "status": "queued",
  "planner": "gemini",
  "layout": "stacked",
  "executionPhase": "reserved",
  "retryable": false,
  "editorUrl": "http://localhost:3000/projects/11cb03c5-ff60-41af-b398-d7d99c3f518a/artifacts/cfa4f328-61eb-4353-8640-3093c474e791?mode=layers"
}
```

| Tình huống | Cách xử lý |
|---|---|
| HTTP 401 hoặc 403 | Kiểm tra bearer, hạn dùng, chủ tài khoản và Origin của client |
| `invalid_request` | Sửa phần đầu vào được nêu trong thông báo |
| `idempotency_conflict` | Khôi phục đúng payload ban đầu khi retry. Dùng key mới cho yêu cầu mới |
| `provider_unavailable` | Kiểm tra cấu hình adapter, rồi gửi lại cùng key |
| Mất phản hồi sau tạo | Gửi lại nguyên input và key. Khi đã có jobId có thể gọi `get_infographic_job` |
| Job thất bại sau khi nhận link | Báo mã lỗi, giữ link bản chữ, kiểm tra lịch sử trước khi tạo yêu cầu trả phí mới |

## Luồng xử lý và nơi sửa code

```mermaid
sequenceDiagram
    participant C as Chat / MCP client
    participant M as InfoCraft MCP
    participant G as Gemini
    participant D as PostgreSQL
    participant W as Image worker
    participant E as Editor Layers
    C->>M: create_infographic
    M->>M: Xác thực chủ tài khoản và kiểm tra input
    M->>D: Tìm yêu cầu cũ của chủ tài khoản
    opt Yêu cầu mới và đã bật Gemini
        M->>G: Tiêu đề, các ý, layout
        G-->>M: Bố cục, thứ tự chỉ số, mô tả ảnh
        M->>M: Kiểm tra JSON và giữ nguyên chữ gốc
    end
    M->>D: Dùng lại yêu cầu cũ hoặc lưu dự án, lớp và kế hoạch cùng giao dịch
    M->>D: Tìm hoặc đặt job theo mã yêu cầu
    M-->>C: editorUrl, jobId, status
    C-->>E: Người dùng mở link
    E->>D: Đọc DocumentSpec qua API có phiên web
    W->>W: Tạo minh họa qua adapter
    W->>D: Lưu asset và phiên bản ảnh
    alt Tài liệu còn ở revision lúc tạo
        W->>D: Gắn assetId vào khung, tăng revision và lưu snapshot
    else Người dùng đã lưu thay đổi
        W->>D: Giữ bản chỉnh sửa, ảnh có trong lịch sử
    end
```

- TV1 phụ trách [đăng ký và dispatch](../../../backend/internal/mcp/server.go), [tạo dự án](../../../backend/internal/mcp/create.go) và [router](../../../backend/internal/platform/httpserver/router.go). Giao dịch cấp phát khóa theo chủ tài khoản vì lúc bắt đầu chưa có project. Yêu cầu trùng trả cùng tài liệu. Sau commit, job dùng khóa `mcp:<request-id>`. Nếu API dừng giữa hai bước, gửi lại cùng key để tiếp tục.
- TV2 phụ trách [dựng lớp](../../../backend/internal/mcp/design.go). Canvas 1080 × 1440, tiêu đề `title`, các ý `point-1` đến `point-4`, khung `mcp-illustration` tại (100, 300), rộng 880 và cao 374. JSON đề xuất cho Gemini là `{"layout":"columns","order":[0,1],"illustrationBrief":"…"}`. Chỉ nhận hoán vị đầy đủ của chỉ số nguồn. Backend tự tính tọa độ và lấy chữ gốc theo chỉ số. Gọi model ngoài transaction, lưu kế hoạch đã chọn trước dispatch. Với layout người dùng chọn rõ ràng, ưu tiên lựa chọn đó.
- TV3 phụ trách [worker](../../../backend/internal/images/worker.go) và adapter. Minh họa nằm trong khung riêng để tránh chữ AI chồng lên chữ canvas. Job thành công cùng lần ghi với việc gắn ảnh qua `editing.CommitTx`. Dùng ảnh fixture cho kiểm thử tự động. Khi đo thật ghi provider, model, kích thước, chi phí và lỗi theo jobId.
- TV4 phụ trách [theo dõi job](../../../frontend/src/features/editor/components/IllustrationSync.tsx) và [ghép ảnh vào bản nháp](../../../frontend/src/features/editor/persistence.ts). Có thể mở link ngay khi job còn chạy.

## Chạy thử

1. Cấu hình database dev và áp dụng đầy đủ migration theo [hướng dẫn backend](../../../backend/README.md). Dùng một user active. Đặt `INFOCRAFT_MCP_WEB_ORIGIN=http://localhost:3000` và đưa origin này vào `CORS_ALLOWED_ORIGINS`. Khi biến mới trống, backend lấy origin đầu tiên. Trên staging dùng địa chỉ HTTPS của web để tạo link Layers.
2. Tạo binding `INFOCRAFT_MCP_TOKENS` theo mục “Thử MCP trên staging” trong README backend. Đặt `USE_MOCK_IMAGE_ADAPTER=true` cho demo fixture. API bật route khi có pool và token hợp lệ hoặc bộ xác minh Bearer.
3. Từ root chạy `go -C backend run ./cmd/api` và `npm --prefix frontend run dev` ở hai terminal. Kết nối MCP client hỗ trợ HTTP Bearer tới `http://127.0.0.1:18080/api/mcp`. Dùng token gốc trong secret input của client. Kiểm tra `tools/list` có `create_infographic`.
4. Gửi câu “Tạo infographic Thử thách đọc sách trong 7 ngày. Mỗi ngày đọc 15 phút, ghi 1 ý chính, ngày thứ 7 chia sẻ với nhóm. Dàn dọc và gửi mình link sửa chữ.” Đối chiếu 15, 1 và 7 trên canvas. Sửa 15 thành 20, kéo một khung, lưu, mở lại và xuất PNG. Chụp ảnh canvas và PNG để so sánh.
5. Test tự động từ root với `TEST_DATABASE_URL` trỏ DB test riêng đã migrate. Test SDK dùng hai user tạm và ảnh fixture.

```powershell
go -C backend test ./internal/mcp -count=1
go -C backend test ./internal/platform/httpserver -run '^TestMCPPostgreSQLIntegration$' -count=1 -v
```

### MCP-01 · Kiểm tra từ client

Trong VS Code, dùng [mcp.json](mcp.json) tại `.vscode/mcp.json` của workspace. Nếu đã có cấu hình, ghép mục `inputs` và `servers.infocraft` vào file hiện tại. Với staging, đổi `url` thành endpoint HTTPS của API kết thúc bằng `/api/mcp`. Nhập token gốc khi client hỏi. Backend giữ SHA-256 của token và UUID của tài khoản dùng để mở link.

| Câu thử trong chat | Hành vi mong đợi |
|---|---|
| “Tạo infographic mới về thói quen đọc sách. Đọc 15 phút và ghi 1 ý mỗi ngày. Gửi link để tôi sửa.” | Agent tự tạo key, gọi `create_infographic` và gửi đúng `editorUrl` kèm trạng thái ảnh |
| “Gửi lại đúng yêu cầu vừa rồi với cùng key vì tôi mất phản hồi.” | Cùng projectId, artifactId, jobId và editorUrl |
| “Ảnh của bản vừa tạo đã xong chưa?” | Gọi `get_infographic_job` với jobId vừa nhận |
| “Tạo thêm ảnh trong dự án có sẵn với projectId …” | Chọn `generate_infographic` cho dự án đó |

### Kết quả MCP-01 ngày 16/12/2026

Nhóm dùng môi trường thử riêng trên máy với PostgreSQL, API Go, bản build Next.js và Bearer tạm. Cấu hình `USE_MOCK_IMAGE_ADAPTER=true` dùng ảnh mẫu. Mô tả tool công bố chế độ ảnh của server để client biết khi nào việc tạo ảnh tính phí. Khi chuyển chế độ, kết nối lại client để tải lại danh sách tool.

**Câu chat đã thử bằng Codex CLI**

> Tạo cho tôi một infographic mới có thể sửa chữ, tiêu đề “Đọc sách 7 ngày”, gồm hai ý “Mỗi ngày đọc 15 phút” và “Ghi lại 1 ý chính”. Dàn dọc, giữ nguyên chữ và số, gửi tôi link mở trình chỉnh sửa.

1. Client tự chọn `create_infographic`, tạo key và gọi `get_infographic_job`. Cả hai trả HTTP 200. Link trong câu trả lời khớp với `editorUrl`, gồm origin web được cấu hình, projectId, artifactId và `?mode=layers`.
2. MCP Inspector CLI 2.19.0 gửi lại hai lần đúng payload của client. Cả hai lần trả cùng job và URL. Test tích hợp PostgreSQL kiểm tra số dự án và job mới đều bằng một.
3. Chrome mở link khi chưa đăng nhập. Trang login giữ đường dẫn và query trong `next`. Sau đăng nhập bằng tài khoản thử, Chrome trở lại đúng URL. Document và ảnh đều trả HTTP 200. Canvas hiển thị đủ ba lớp chữ ở phiên bản 3.
4. Đổi tiêu đề thành “Đọc sách 14 ngày”, lưu và tải lại trang. Canvas hiển thị đúng tiêu đề mới ở phiên bản 4.

Khi có staging HTTPS, chạy lại câu chat trên với địa chỉ API và web của staging, tài khoản thử tương ứng và Bearer mới. Phần kiểm thử ảnh thật thuộc MCP-03.

### MCP-02 · Cấu hình và bàn giao kế hoạch cho worker

Áp dụng migration [00021](../../../backend/db/migrations/00021_mcp_design_plan.sql) bằng Goose trước khi chạy backend mới. Cấu hình trong `backend/.env`, dùng `GEMINI_API_KEY` của backend và khởi động lại API. Kết nối lại client để cập nhật mô tả công cụ.

```dotenv
INFOCRAFT_MCP_GEMINI_PLANNING=true
GEMINI_MODEL=gemini-3.1-flash-lite
USE_MOCK_IMAGE_ADAPTER=true
```

Mặc định tính năng Gemini tắt. Bật tùy chọn này cho phép gửi tiêu đề, các ý và yêu cầu bố cục tới Gemini. Phí sinh văn bản độc lập với chế độ ảnh mock. Dùng một key yêu cầu mới để thử từng trường hợp.

| Tình huống | Kết quả |
|---|---|
| `auto` và Gemini trả kế hoạch hợp lệ | `planner=gemini`, `layout` là bố cục đã chọn |
| Đã yêu cầu bố cục cụ thể | Giữ bố cục người dùng chọn. Gemini vẫn có thể sắp thứ tự và mô tả ảnh |
| Tắt tính năng, thiếu khóa, lỗi provider, quá 12 giây hoặc JSON sai | `planner=rules`, giữ thứ tự gốc và gợi ý bố cục dựa vào nội dung |
| Gửi lại sau khi đã lưu | Dùng lại kế hoạch và job. Thay đổi cấu hình không làm đổi kết quả cũ |

[Planner](../../../backend/internal/mcp/planner.go) chỉ nhận đủ các chỉ số từ 0 đến số ý trừ 1, mỗi chỉ số đúng một lần. Backend chọn nguyên văn từng ý và tính tọa độ. `illustrationBrief` dài tối đa 300 ký tự, chỉ dùng cho prompt ảnh. PostgreSQL lưu `layout`, `order`, `illustrationBrief` nếu có và `source` trong `mcp_requests.design_plan` cùng giao dịch với tài liệu. Worker nhận prompt qua job hiện có.

Các lượt gọi đồng thời cùng payload và chủ tài khoản chia sẻ một lần lập kế hoạch trong cùng tiến trình API. Nếu chạy nhiều replica, mỗi replica có thể gọi Gemini trước khi nhìn thấy giao dịch của replica khác. Tất cả dùng kế hoạch được lưu đầu tiên.

**Thử nghiệm trên máy với một lượt Gemini thật.** Với “Đọc sách 7 ngày”, Gemini chọn `stacked`. Tài liệu giữ nguyên “Mỗi ngày đọc 15 phút” và “Ghi lại 1 ý chính”. Sau khi khởi động lại API với Gemini tắt, hai lượt gửi lại trả cùng job, link, bố cục và nguồn kế hoạch. Ảnh minh họa dùng fixture. Test tích hợp riêng mô phỏng đổi thứ tự, kiểm tra dữ kiện “25% hộ dân”, “12 lít/ngày” và prompt ảnh đã lưu.

### MCP-03 · Từ mô tả ảnh đến canvas

Bật Gemini như MCP-02, đặt `USE_MOCK_IMAGE_ADAPTER=false`, cấu hình `GPTI2_API_KEY`, `GPTI2_MODEL=gpt-image-2` và `GPTI2_QUALITY=low` rồi khởi động lại API. Dùng dữ liệu mẫu vì cả hai nhà cung cấp đều nhận dữ liệu và có thể tính phí. Giữ mock cho CI.

1. Gọi `create_infographic` với một khóa mới. Khi Gemini trả kế hoạch hợp lệ, worker nhận mô tả ảnh từ `illustrationBrief`. Khi lập kế hoạch bằng quy tắc, prompt dùng tiêu đề và các ý làm chủ đề.
2. Job lưu `illustrationOnly=true` trong JSON để GPTi2 bỏ phần chỉ dẫn vẽ chữ của prompt thông thường. Ảnh 1280 × 544 và khung 880 × 374 có cùng tỷ lệ 40:17. Khung bắt đầu ở (100, 300), kết thúc ở y = 674. Các hàng chữ bắt đầu bên dưới khung và được dàn theo số ý và độ dài nội dung. Chế độ `contain` giữ nguyên ảnh nếu kích thước thực tế khác dự kiến.
3. Nếu job thất bại, mở `editorUrl` để sửa bản chữ. Lỗi đồng bộ không kích hoạt gửi lại qua endpoint async. Gửi lại cùng khóa và nội dung trả về job cũ. Khóa mới tạo dự án mới và có thể phát sinh phí.

**Kiểm tra cục bộ ngày 16/12/2026.** MCP Inspector gọi tool với “Đọc sách 7 ngày”, bố cục `stacked`. Job `6a4a4c52-88ba-47d7-b858-1115d925a302` trả PNG 1280 × 544. Ảnh có sách mở và bút, kiểm tra bằng mắt thấy trang giấy trống. Sau đăng nhập, Chrome mở đúng Layers ở revision 3, tải ảnh HTTP 200 và hiển thị “Mỗi ngày đọc 15 phút”, “Ghi lại 1 ý chính”. Hai ý ngắn còn cách xa nhau. Bảng giá giao diện ước tính 50 đồng cho ảnh low, chưa đối soát phí thực tế. Kết quả một mẫu không bảo đảm mọi ảnh đều sạch chữ.

### MCP-04 · Mở Layers trước khi có ảnh

Editor tra cứu job tạo ảnh mới nhất của artifact khi lớp `mcp-illustration` còn trống và cho phép sửa. Sau khi xác nhận đúng dự án, tài liệu, lớp và khóa MCP, Editor theo dõi ID job mỗi 2 giây. Khi đổi phiên hoặc rời Editor, yêu cầu đang chờ bị hủy. Nút **Kiểm tra lại** chỉ đọc trạng thái.

| Tình huống | Kết quả |
|---|---|
| Mở bản chữ r2, chưa chỉnh | Khi worker gắn ảnh, canvas tự nhận r3 và giữ trạng thái đã lưu |
| Sửa chữ nhưng chưa lưu | Nếu r3 chỉ thêm ảnh, Editor chuyển bản nháp sang nền r3 và giữ nội dung đang sửa. Bấm Lưu để tạo r4 |
| Lưu trước khi worker hoàn tất | Worker giữ nguyên tài liệu. Chọn **Thêm ảnh từ lịch sử**, sau đó lưu |
| Tab khác thay đổi thêm nội dung | Không tự ghép. Kiểm tra lịch sử và giữ lại nội dung cần thiết trước khi tải lại |
| Job thất bại | Bản chữ vẫn lưu và xuất PNG được |

Thiết kế mới căn giữa tiêu đề, chọn cỡ chữ theo độ dài và số hàng, căn lề nội dung theo khung ảnh, thêm đường phân cách. Tài liệu cũ giữ nguyên bố cục. Cỡ chữ là ước lượng, cần kiểm tra ngắt dòng khi thay nội dung dài.

Ngày 16/12/2026, nhóm thử MCP Inspector, API Go, PostgreSQL tạm và Chrome 390 px dark mode. Provider cục bộ trả chậm ảnh GPTi2 từ MCP-03. Khi r2 đang mở, đổi “Đọc sách 7 ngày” thành “Đọc sách 9 ngày”, nhận ảnh, lưu r4, mở lịch sử và xuất PNG 1080 × 1440. Các test Playwright trong `tests/generation/text-layers.spec.ts` dùng API giả lập ở 320, 390 và 1440 px.

### MCP-05 · Kiểm thử từ chat đến PNG

Ngày 16/12/2026, Codex CLI nhận câu chat mẫu, gọi `create_infographic` và trả đúng `editorUrl`. Hai lần gửi lại cùng khóa trả cùng job. API Go và PostgreSQL chạy riêng trên máy. Provider ảnh cục bộ trả chậm ảnh GPTi2 từ MCP-03 để người kiểm thử có thời gian thao tác khi job còn chạy.

1. Đăng nhập với tài khoản chủ sở hữu và mở link ở 390 px, dark mode. Đổi tiêu đề thành “Đọc sách 9 ngày”. Chặn yêu cầu theo dõi job một lần để mô phỏng mất kết nối. Sau khi bỏ chặn, bấm **Kiểm tra lại**. Ảnh xuất hiện và tiêu đề đang sửa được giữ.
2. Chọn lớp tiêu đề, kéo trực tiếp trong viền chọn bằng cảm ứng mô phỏng. Vị trí dọc đổi từ 96 xuống 167 trên canvas thật. Lưu r4, mở **Lịch sử & Xuất** và kiểm tra ảnh, chữ tiếng Việt và vị trí tiêu đề trong PNG 1080 × 1440.
3. Mở cùng link với tài khoản thứ hai. API trả 404 cho dự án và từ chối đọc tài liệu, lịch sử và job với cùng mã. Kiểm thử tích hợp MCP kiểm tra thêm quyền đọc ảnh và tra trạng thái job bằng token tài khoản khác.

Test Playwright bao phủ các kích thước 320, 390 và 1440 px. Thao tác kéo được kiểm tra bằng sự kiện cảm ứng của Chrome. Khi demo cần kết quả ổn định, dùng môi trường thử riêng và cấu hình ảnh mock theo MCP-01. Có thể mở link đã tạo sẵn bằng tài khoản chủ sở hữu để trình diễn chỉnh sửa, lịch sử và xuất PNG.

### MCP-06 · Kiểm tra tích hợp trước khi merge

Migration MCP dùng `00021_mcp_design_plan.sql`. Phiên bản `00020` trên `main` thuộc BYOK Batch. Nếu từng chạy bản MCP cũ có migration MCP số `00020` trên PostgreSQL thử dùng một lần, tạo lại DB thử từ bộ migration mới. Với DB cần giữ dữ liệu đã chạy bản MCP cũ, xác minh schema và lịch sử Goose trước khi nâng cấp vì Goose chỉ phân biệt theo số phiên bản.

### Tiêu chí hoàn thành demo

- [x] Client SDK tạo được bản có lớp chữ, trả URL đúng route, hai yêu cầu đồng thời tạo cùng job.
- [x] API web trả bản chữ ở revision 2 cho chủ sở hữu và trả HTTP 404 khi tài khoản khác đọc cùng artifact.
- [x] Worker gắn ảnh fixture vào đúng tài liệu ở revision 3. API web trả đúng asset của job và giữ nguyên chữ, số liệu, đơn vị.
- [x] Gửi lại đúng yêu cầu sau khi hoàn tất trả cùng job, link, trạng thái thành công và mã phiên bản ảnh. Đổi nội dung với cùng key trả `idempotency_conflict`.
- [x] Nếu người dùng đã lưu thay đổi khi chờ ảnh, worker giữ bản đã sửa và lưu ảnh vào lịch sử.
- [x] Một phiên chat thật trả link mở đúng dự án trên môi trường thử riêng, kể cả sau đăng nhập lại.
- [x] Gemini chọn bố cục, backend giữ các lớp chữ và lưu kế hoạch cho các lượt gửi lại.
- [x] GPTi2 tạo ảnh thật, có kết quả kiểm tra chữ và số liệu.
- [x] Mở link trong lúc chạy, nhận ảnh, giữ bản nháp, kiểm tra sửa chữ, lịch sử và PNG trên mobile và dark mode.
- [x] Kéo khung bằng cảm ứng mô phỏng trong Chrome, lưu lại vị trí và đối chiếu PNG.
- [x] Xác minh tài khoản thứ hai không đọc được tài liệu và phục hồi bản nháp sau khi kết nối gián đoạn.
