# Bàn giao InfoCraft MCP

**Hiện trạng ngày 17/12/2026.** MCP-00 đến MCP-06 đã triển khai và kiểm tra, đồng thời đã bổ sung luồng chọn đầu ra (PNG hoàn chỉnh / Canvas Editor), gợi ý bố cục (`suggest_infographic_layouts`), xuất PNG qua MCP (`get_infographic_png`), chỉnh ảnh theo phiên bản (`edit_infographic`, `list_infographic_versions`), nhận diện file ảnh gốc (`match_infographic_version` + migration `00025`) và công cụ CLI `cmd/mcp-smoke`. Luồng từ chat đến Editor và PNG chạy được trên môi trường cục bộ riêng. Benchmark đã dùng Gemini và GPTi2 thật. Commit nền `f99c219` trên `feat/mcp` đã qua cả bốn job CI; các thay đổi mới đang ở `feat/mcp` sẵn sàng để đồng đội kiểm thử trước khi nghiệm thu staging HTTPS và production. [Commit nền](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/commit/f99c219b396232d9551b7522674f4000c36821bc) · [GitHub Actions](https://github.com/hoanghaitapcode/AI-Agent-for-infographic-generation/actions/runs/49755971458)

## 1. Chức năng đã bàn giao

| Mốc | Chức năng | Kết quả |
|---|---|---|
| MCP-00 | Máy chủ MCP Streamable HTTP tại `/api/mcp`, xác thực Bearer theo tài khoản, tạo dự án và tài liệu Layers, đặt job ảnh | Mỗi yêu cầu có khóa chống tạo trùng. Link Editor mở bằng phiên web của chủ sở hữu |
| MCP-01 | Codex CLI nhận yêu cầu bằng tiếng Việt, gọi tool và gửi link trong chat | Đã thử cả đăng nhập rồi quay về link gốc. Hai lượt gọi lại giữ cùng job và URL |
| MCP-02 | Gemini đề xuất bố cục, thứ tự ý và `illustrationBrief` | Backend kiểm tra kết quả, giữ nguyên từng ý và lưu kế hoạch. Khi Gemini lỗi hoặc tắt, dùng quy tắc |
| MCP-03 | GPTi2 sinh minh họa từ brief, worker lưu asset và phiên bản ảnh | Ảnh 1280 × 544 khớp khung 880 × 374. Chữ vẫn là lớp sửa được. Job ảnh lỗi vẫn mở được bản chữ |
| MCP-04 | Theo dõi ảnh trong Editor, đồng bộ vào bản nháp, lịch sử, xuất PNG | Tự nhận ảnh nếu máy chủ chỉ thêm ảnh. Bản đã sửa vẫn giữ nguyên khi có xung đột |
| MCP-05 | Kiểm thử hai tài khoản, mất kết nối, kéo lớp, giao diện sáng/tối | Chủ sở hữu chỉnh sửa và xuất PNG được. Tài khoản khác bị chặn. Đã dùng Chrome mô phỏng cảm ứng |
| MCP-06 | Kiểm thử tích hợp với `main` và benchmark 10 mẫu | Sửa trùng migration và lỗi ESLint khi quét đầu ra test. Cả bốn job CI đạt |

### Các tool đang có

| Tool | Khi dùng | Đầu ra chính |
|---|---|---|
| `suggest_infographic_layouts` | Nhận tiêu đề, các ý và cách xuất đã chọn | Nếu chưa chọn cách xuất, trả hai lựa chọn. Sau khi chọn, trả các bố cục phù hợp |
| `create_infographic` | Tạo infographic từ nội dung, bố cục và đầu ra đã chọn | `projectId`, `artifactId`, `jobId`, `editorUrl`, trạng thái ảnh, nguồn kế hoạch và bố cục |
| `edit_infographic` | Chỉnh một phiên bản ảnh bằng prompt trong cùng artifact | Job chỉnh ảnh, sau khi thành công sinh phiên bản mới |
| `list_infographic_versions` | Xem lịch sử và chọn ảnh nguồn cũ | Số phiên bản, ID phiên bản, ID phiên bản nguồn và đường dẫn ảnh |
| `match_infographic_version` | Tìm file trong các project của tài khoản, có thể giới hạn theo project hoặc artifact | Khớp duy nhất trả ba ID để sửa tiếp. Khớp nhiều trả các project, artifact và phiên bản để chọn |
| `get_infographic_png` | Nhận PNG từ lượt tạo hoặc lượt chỉnh | Trạng thái hoặc PNG kèm đường dẫn tải yêu cầu token MCP và ID phiên bản |
| `get_infographic_job` | Kiểm tra tiến độ của job đã biết | Trạng thái, mã lỗi nếu có và đường dẫn ảnh minh họa khi thành công |
| `generate_infographic` | Sinh ảnh cho dự án đã có với `projectId` và đích hợp lệ | Job sinh ảnh của dự án hiện hữu |

`create_infographic` dùng phí nền tảng. `title` nhận 1–80 ký tự, `content` nhận 1–4 ý, mỗi ý 1–90 ký tự. `layout` có `auto`, `stacked` và `columns`. Dùng lại `idempotencyKey` khi gửi lại cùng nội dung. Cùng khóa với nội dung khác trả `idempotency_conflict`. [Hợp đồng cùng ví dụ JSON](README.md#hợp-đồng-công-khai)

### Luồng dữ liệu

```mermaid
flowchart LR
    A[Chat] --> B[Go MCP API]
    B --> O[Người dùng chọn PNG hoặc Canvas Editor]
    O --> C[Đề xuất bố cục bằng Gemini hoặc quy tắc]
    C --> J[Người dùng chọn bố cục]
    J --> D[PostgreSQL lưu tài liệu và kế hoạch]
    D --> E[Trả link Layers]
    D --> F[Worker yêu cầu ảnh cả chữ hoặc chỉ minh họa theo chế độ]
    F --> G[Lưu ảnh và lịch sử]
    E --> H[Editor Next.js]
    G --> H
    H --> I[Lưu và xuất PNG]
    G --> K[MCP trả PNG do provider tạo]
```

MCP xác thực tài khoản từ Bearer. Editor xác thực lại bằng cookie web. Tài liệu 1080 × 1440 chứa lớp chữ, ảnh và đường phân cách riêng. Tài liệu chữ thường ở revision 2 khi link được trả. Worker có thể gắn ảnh và tạo revision 3 nếu tài liệu vẫn ở phiên bản dự kiến.

| Khi ảnh về | Editor xử lý |
|---|---|
| Tab sạch | Tải phiên bản có ảnh |
| Đang sửa và máy chủ chỉ thêm ảnh | Ghép ảnh vào bản nháp, giữ phần sửa. Bấm **Lưu** để tạo phiên bản tiếp theo |
| Đã lưu trước khi ảnh hoàn tất | Chọn **Thêm ảnh từ lịch sử** rồi lưu |
| Có thay đổi khác từ tab khác | Giữ bản nháp và thông báo kiểm tra lịch sử |
| Mất kết nối | Khi mạng trở lại, bấm **Kiểm tra lại** để đọc trạng thái job hiện tại |
| Job ảnh thất bại | Tiếp tục sửa, lưu và xuất bản chữ. Gửi lại cùng khóa trả job cũ |

## 2. Cách dựng và test

### Dựng môi trường

1. Dùng PostgreSQL thử riêng hoặc một nhánh database Supabase dành cho kiểm thử. Cấu hình `backend/.env` từ mẫu và chạy Goose đến phiên bản mới nhất (`00026`). Trên nhánh ghép, `00020` thuộc BYOK Batch. Các version `00021`–`00023` thuộc main; migration `00024` bổ sung cột `mcp_requests.design_plan` nếu thiếu. Migration `00025` bổ sung bảng fingerprint để `match_infographic_version` nhận diện PNG xuất từ MCP. Migration `00026` bổ sung schema main còn thiếu trên DB đã dùng số version cũ của MCP. Worker ảnh đọc chung bảng `jobs`, nên chỉ chạy worker mock trên database dành riêng cho kiểm thử. [Cài đặt và migration backend](../../../backend/README.md)
2. Đặt `INFOCRAFT_MCP_WEB_ORIGIN=http://localhost:3000` và cho phép origin đó trong `CORS_ALLOWED_ORIGINS`. Frontend dùng `API_INTERNAL_URL=http://127.0.0.1:18080`. Chạy từ root ở hai terminal bằng `go -C backend run ./cmd/api` và `npm --prefix frontend run dev` sau khi đã cài dependencies.
3. Tạo tài khoản A và B. Tạo token riêng, có hạn dùng cho A. Cấu hình `INFOCRAFT_MCP_TOKENS` với UUID tài khoản, SHA-256 của token và `expiresAt`. Nhập token gốc vào phần bí mật của client. [Cấu hình token](../../../backend/README.md#thử-mcp-trên-staging) · [Cấu hình VS Code mẫu](mcp.json)
4. Kết nối MCP client tới `http://127.0.0.1:18080/api/mcp`, chạy `tools/list` và đối chiếu các tool ở trên. Bắt đầu bằng `USE_MOCK_IMAGE_ADAPTER=true` và `INFOCRAFT_MCP_GEMINI_PLANNING=false`. Để thử ảnh thật, chuyển mock sang `false` và cấu hình khóa GPTi2, model `gpt-image-2`, quality `low`. Để thử planner thật, bật Gemini và cấu hình khóa tương ứng. Hai dịch vụ tính phí riêng.

### Kịch bản nghiệm thu thủ công

| Ca test | Thao tác | Kết quả cần thấy |
|---|---|---|
| Chọn bố cục và đầu ra | Gửi “Tạo infographic về chuyện Cô bé quàng khăn đỏ”, chọn Khung truyện và PNG. Thử lại với Canvas Editor bằng khóa mới | Với PNG, MCP gợi ý từ danh mục Studio, gửi mẫu và toàn bộ chữ cho provider, rồi trả ảnh provider qua `get_infographic_png`. Với Editor, MCP cho chọn dọc hoặc hai cột và trả link đến các lớp chữ kéo thả |
| Chỉnh ảnh cùng phiên chat | Sau khi nhận ảnh PNG, yêu cầu “Sửa ảnh này, đổi nền sang xanh đậm” hoặc “Thêm mốc từ năm 1700” | Agent giữ `projectId`, `artifactId`, `versionId` trước đó để gọi `edit_infographic`, tạo phiên bản mới trong cùng artifact và trả PNG mới qua `get_infographic_png` |
| Khớp ảnh trong chat mới | Mở phiên chat mới, gửi **file PNG gốc** đã tải từ `get_infographic_png` và yêu cầu chỉnh sửa | Agent tính SHA-256 (hoặc gửi base64) gọi `match_infographic_version`, nhận `status: "matched"` kèm 3 ID rồi gọi `edit_infographic`. Nếu chat UI tự nén ảnh sang `.jpg` gây `no_match`, trỏ trực tiếp file PNG gốc hoặc cung cấp `projectId`, `artifactId` và số phiên bản |
| Xem và sửa từ phiên bản cũ | Yêu cầu “Xem các phiên bản ảnh trước và sửa lại từ bản v1” | Agent gọi `list_infographic_versions`, lấy `versionId` của v1 để gọi `edit_infographic`, sinh v3 mà vẫn giữ nguyên v2 trong lịch sử |
| Tạo từ chat | Yêu cầu infographic “Đọc sách 7 ngày”, hai ý “Mỗi ngày đọc 15 phút” và “Ghi lại 1 ý chính”, bố cục dọc | Chat gửi nguyên link Layers và báo trạng thái ảnh |
| Gửi lại | Gọi lại với cùng payload và khóa. Sau đó đổi một ý nhưng giữ khóa | Lượt đầu trả cùng dự án, tài liệu, job và link. Lượt sau trả `idempotency_conflict` |
| Đăng nhập và phân quyền | Mở link khi chưa login, đăng nhập A. Mở cùng link trong cửa sổ khác bằng B | A quay lại đúng Editor. B nhận 404 khi đọc tài liệu, lịch sử và job |
| Ảnh về trong lúc sửa | Mở link khi job đang chạy, đổi tiêu đề thành “Đọc sách 9 ngày” | Ảnh xuất hiện và tiêu đề mới vẫn ở bản nháp |
| Lưu trước khi có ảnh | Lưu chữ khi job còn chạy. Khi ảnh hoàn tất, chọn **Thêm ảnh từ lịch sử** | Tiêu đề đã lưu được giữ. Bấm **Lưu** thêm một lần để giữ ảnh |
| Mất kết nối | Chặn yêu cầu đọc trạng thái job khi đang sửa. Bỏ chặn rồi bấm **Kiểm tra lại** | Nội dung đang sửa vẫn còn. Tiếp tục theo dõi đúng job |
| Mobile, dark mode và PNG | Kiểm tra ở 320, 390 và 1440 px. Chọn lớp, kéo viền, lưu, mở **Lịch sử & Xuất**, tải PNG | PNG 1080 × 1440 khớp ảnh, chữ và vị trí lớp trong snapshot đã lưu |

Để tái hiện các ca mở sớm và mất kết nối một cách ổn định, dùng fixture hoặc provider cục bộ trả chậm. Khi dùng mock mặc định, ảnh có thể hoàn tất trước khi mở được Editor.

### Chạy test tự động

Chạy từ root với Go và Node theo phiên bản repo. Với kiểm thử tích hợp MCP, đặt `TEST_DATABASE_URL` trỏ PostgreSQL thử đã migrate. Lệnh `--provision --required` cần Docker, Goose đúng phiên bản và quyền tạo DB thử.

```powershell
go -C backend test ./internal/mcp -count=1
go -C backend test ./internal/platform/httpserver -run '^TestMCPPostgreSQLIntegration$' -count=1 -v
node scripts/verification/fast.mjs backend
node scripts/verification/fast.mjs frontend
node scripts/verification/database.mjs --provision --required
node --test scripts/verification/browser.test.mjs
```

Browser gate dùng bản build production, fixture HTTP và Chromium của Playwright. [Workflow CI](../../../.github/workflows/ci.yml) · [Playwright cho Layers và PNG](../../../frontend/tests/generation/text-layers.spec.ts) · [Kiểm thử tích hợp MCP](../../../backend/internal/platform/httpserver/mcp_integration_test.go)

## 3. Kết quả nghiệm thu đã có

- Bốn job GitHub Actions đạt trên `f99c219`. Bộ production browser chạy tại máy đạt 81/81.
- MCP-05 kiểm tra chat thật và API Go/PostgreSQL thật trên máy. Nhà cung cấp giả lập trả ảnh GPTi2 đã sinh từ MCP-03 để kiểm soát thời điểm ảnh xuất hiện.
- MCP-06 chạy 5 mẫu Việt và 5 mẫu Anh với Gemini thật và GPTi2 thật. **10/10** giữ nội dung và gắn đúng ảnh. **8/10** dùng kế hoạch Gemini và **2/10** dùng bố cục dự phòng. Phép đo trong Chrome không phát hiện chữ tràn. Quan sát ảnh không thấy chữ hoặc số đọc được.
- Thời gian trả link **2,53–7,39 giây**. Thời gian ảnh sẵn sàng **48,07–231,33 giây**, gồm thời gian xếp hàng của một worker và khoảng kiểm tra trạng thái. GPTi2 báo **500 đồng cho 10 ảnh low**. Phí Gemini chưa được đối soát.

## 4. Phần còn thiếu và bàn giao tiếp

| Ưu tiên | Phần còn thiếu | Người tiếp nhận và điều kiện nghiệm thu |
|---|---|---|
| Trước khi đưa lên staging | Endpoint HTTPS, cấu hình origin và token, vận hành worker và lưu trữ | TV1 + TV3. Chạy lại chat → đăng nhập → Editor → ảnh → PNG trên staging, kiểm tra cả tài khoản A/B và token hết hạn |
| Trước khi mở cho người dùng ngoài nhóm | Cấp và thu hồi quyền truy cập qua cơ chế phù hợp cho triển khai từ xa | TV1. Hiện dùng Bearer cấu hình theo tài khoản. Tích hợp OAuth cho MCP từ xa và quy trình vòng đời token còn thiếu |
| Trước khi chốt trải nghiệm mobile | Thử trên thiết bị cảm ứng thật | TV4. Đã kiểm tra bằng Chrome mô phỏng. Cần thử cuộn trang, kéo khung và tải PNG trên thiết bị mục tiêu |
| Khi mở rộng tải | Đo thời gian chờ, số lỗi và chi phí với nhiều replica dưới tải thực tế | TV2 + TV3. Đã kiểm tra chống tạo job trùng với hai replica ở local. Hai replica vẫn có thể cùng lập kế hoạch trước khi một kế hoạch được lưu. Benchmark với provider thật hiện có 10 mẫu và một worker |
| Khi mở rộng chất lượng thiết kế | Hỗ trợ nhiều kiểu bố cục, nội dung dài và kiểm tra chữ AI vẽ trong ảnh | TV2 + TV4. Hiện có dọc và hai cột cho tối đa bốn ý. Chữ dài sau chỉnh sửa cần soát preview trước khi xuất. Kết quả ảnh sạch chữ dựa trên quan sát 10 mẫu |
| Theo phạm vi sản phẩm | BYOK cho `create_infographic`, RAG cá nhân hóa, fine-tuning hoặc xử lý watermark chuyên biệt | Chủ sản phẩm chốt phạm vi. Prompt ảnh hiện yêu cầu tránh watermark. Những chức năng này chưa được nghiệm thu trong MCP-00 đến MCP-06 |

### Kiểm tra backend local bằng CLI

Dùng PostgreSQL thử đã migrate đến `00026` (phiên bản mới nhất). Khởi động API với `USE_MOCK_IMAGE_ADAPTER=true` và `INFOCRAFT_MCP_GEMINI_PLANNING=false`. Cấu hình ba token thử như phần staging bên dưới, dùng hai tài khoản local. Dùng origin web đã cấu hình cho API để kiểm tra link Editor.

```powershell
go -C backend run ./cmd/mcp-smoke -api http://127.0.0.1:18080
go -C backend run ./cmd/mcp-smoke -api http://127.0.0.1:18080 `
  -web http://localhost:3000 -create-key smoke-local-001
go -C backend run ./cmd/mcp-smoke -api http://127.0.0.1:18080 `
  -job '<UUID ở dòng Job của lệnh trên>'
```

Đã chạy cả ba lệnh với hai tiến trình Go, một PostgreSQL tạm và kho ảnh local dùng chung. Gửi lại cùng khóa qua tiến trình kia trả cùng link và cùng job. Database có đúng một dự án, một yêu cầu MCP và một job ảnh. Worker lưu phiên bản ảnh, chủ sở hữu tải được ảnh, tài khoản thứ hai bị chặn khi tra job và tải ảnh. Token hết hạn nhận 401.

### Kết nối Claude Code và agent của Google

Khi agent chạy trên cùng máy với backend, dùng cùng endpoint Streamable HTTP và token của tài khoản thử InfoCraft. Đặt `$mcpUrl` là URL kết thúc bằng `/api/mcp` và nạp token thử vào `INFOCRAFT_MCP_TEST_TOKEN` trong PowerShell trước khi chạy một trong các lệnh sau.

```powershell
# Claude Code
claude mcp add --transport http infocraft $mcpUrl --header "Authorization: Bearer $env:INFOCRAFT_MCP_TEST_TOKEN"

# Google Antigravity CLI
agy mcp add --type http -H "Authorization: Bearer $env:INFOCRAFT_MCP_TEST_TOKEN" infocraft $mcpUrl
```

Các lệnh này lưu token thử trong cấu hình local của client. Claude Code quản lý kết nối bằng `/mcp`; Antigravity CLI dùng `agy mcp list`. Google chuyển người dùng Gemini CLI cá nhân sang Antigravity CLI. [Claude Code MCP](https://code.claude.com/docs/en/mcp) · [Antigravity CLI MCP](https://antigravity.google/docs/mcp/?tab=cli) · [Thông báo của Google](https://developers.google.com/gemini-code-assist/docs/deprecations/code-assist-individuals)

Cách test trên antigravity IDE
```powershell
# Chạy Backend bằng lệnh dưới. Thay userID bằng UUID(lên supabase lấy) tài khoản mình sẽ dùng để check trên SaaS. Ảnh được tạo ra sẽ thuộc projects trong tài khoản này. Sau khi chạy xong thì sẽ có 1 token được dán vào clipboard của mình. Dán token này ở bước kế tiếp. Để sử dụng AI gợi ý bố cục thì thêm vào env. INFOCRAFT_MCP_GEMINI_PLANNING=true
& {
    $ErrorActionPreference = 'Stop'
    $userId = [guid]'1fd6b771-f5a1-4dbb-b56b-190e7a871465'

    $bytes = New-Object byte[] 32
    $rng = [Security.Cryptography.RandomNumberGenerator]::Create()
    try { $rng.GetBytes($bytes) } finally { $rng.Dispose() }
    $token = [BitConverter]::ToString($bytes).Replace('-', '')

    $sha = [Security.Cryptography.SHA256]::Create()
    try {
        $hash = [BitConverter]::ToString(
            $sha.ComputeHash([Text.Encoding]::UTF8.GetBytes($token))
        ).Replace('-', '')
    } finally { $sha.Dispose() }

    $env:INFOCRAFT_MCP_TOKENS = ConvertTo-Json -Compress -InputObject @(
        @{
            userId    = "$userId"
            sha256    = $hash
            expiresAt = [DateTime]::UtcNow.AddHours(2).ToString('o')
        }
    )

    $env:PGSSLMODE = 'require'
    Set-Clipboard -Value $token
    go -C backend run ./cmd/api
}
```

Ctrl + Shift + P -> Manage MCP servers -> View raw config
Thêm mục infocraft vào trong mcpServers. Giữ lại các MCP đã có trong file (nếu đã đang sử dụng nhiều mcp). Còn nếu trang raw config đang trống thì dán cả đoạn này vào:
```json
{
  "mcpServers": {
    "infocraft": {
      "serverUrl": "http://127.0.0.1:18080/api/mcp",
      "headers": {
        "Authorization": "Bearer DÁN_TOKEN_MCP_INFOCRAFT_VÀO_ĐÂY"
      }
    }
  }
}
```
Quay lại Manage MCPs và refresh.



Cách test với agent codex:
Sidebar -> Plugins -> Manage -> Add -> Add MCP Server
Trong màn hình Connect to a custom MCP của Codex, bạn điền như sau:

Name: infocraft

Type: chọn Streamable HTTP (không chọn STDIO)

URL: http://127.0.0.1:18080/api/mcp

Xác thực token:

Bearer token env var: để trống
Headers:
  Key: Authorization
  Value: Bearer <Ctrl+V dán token từ clipboard> (nhớ có 1 dấu cách sau chữ Bearer)
Headers from environment variables: để trống

### Kiểm tra staging bằng CLI

Nạp `INFOCRAFT_SMOKE_OWNER_TOKEN`, `INFOCRAFT_SMOKE_OTHER_TOKEN` và `INFOCRAFT_SMOKE_EXPIRED_TOKEN` từ kho bí mật. Hai khóa đầu thuộc hai tài khoản staging khác nhau và còn hạn. Khóa thứ ba phải là khóa đã hết hạn trong cấu hình staging. Nhập theo cách tránh ghi vào lịch sử terminal. Thay hai origin ví dụ bên dưới bằng địa chỉ staging thật. API từ xa phải dùng HTTPS.

```powershell
# Chỉ kiểm tra tools/list, xác thực hai tài khoản và token hết hạn.
go -C backend run ./cmd/mcp-smoke -api https://api.staging.example.com

# Sinh và gửi lại một mẫu miễn phí. Bật adapter ảnh mock và tắt Gemini planning.
go -C backend run ./cmd/mcp-smoke -api https://api.staging.example.com `
  -web https://web.staging.example.com -create-key smoke-staging-001

# Kiểm tra một job staging đã có mà không tạo thêm dự án hay gọi provider.
go -C backend run ./cmd/mcp-smoke -api https://api.staging.example.com `
  -job '<job UUID của tài khoản chủ sở hữu>'
```

Dùng lại cùng `-create-key` khi thử lại bộ mẫu. CLI đối chiếu origin và đường dẫn Editor, ID dự án, artifact và job sau khi gửi lại. Với `-job` hoặc `-create-key`, lệnh chờ job thành công, kiểm tra phiên bản ảnh và tải ảnh qua quyền chủ sở hữu. Tài khoản thứ hai phải nhận `not_found` khi tra job và 404 khi tải ảnh. Lệnh trả mã thoát khác 0 nếu một bước thất bại.

Sau khi CLI đạt, chạy lại ca chat → đăng nhập → Layers → lưu → PNG trong bảng nghiệm thu trên địa chỉ staging. Mở link bằng tài khoản A và B, kiểm tra trên thiết bị cảm ứng thật và ghi kết quả cùng commit triển khai. CLI dùng Bearer, nên phiên web và PNG cần được kiểm tra bằng trình duyệt.

### Điểm vào mã nguồn

- Tool, xác thực và giao dịch tạo thiết kế. [server.go](../../../backend/internal/mcp/server.go) · [auth.go](../../../backend/internal/mcp/auth.go) · [create.go](../../../backend/internal/mcp/create.go) · [suggest.go](../../../backend/internal/mcp/suggest.go)
- Chỉnh sửa ảnh, khớp phiên bản, xuất PNG và CLI smoke test. [edit.go](../../../backend/internal/mcp/edit.go) · [match.go](../../../backend/internal/mcp/match.go) · [export.go](../../../backend/internal/mcp/export.go) · [render_png.go](../../../backend/internal/mcp/render_png.go) · [mcp-smoke/main.go](../../../backend/cmd/mcp-smoke/main.go)
- Kế hoạch, bố cục, worker và adapter ảnh. [planner.go](../../../backend/internal/mcp/planner.go) · [design.go](../../../backend/internal/mcp/design.go) · [worker.go](../../../backend/internal/images/worker.go) · [gpti2.go](../../../backend/internal/images/provider/gpti2.go)
- Đồng bộ Editor, kéo khung và PNG. [IllustrationSync.tsx](../../../frontend/src/features/editor/components/IllustrationSync.tsx) · [persistence.ts](../../../frontend/src/features/editor/persistence.ts) · [PlaceholderCanvas.tsx](../../../frontend/src/features/editor/canvas/PlaceholderCanvas.tsx) · [exportPng.ts](../../../frontend/src/features/data-versions/export/exportPng.ts)
