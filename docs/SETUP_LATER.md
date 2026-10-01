# Hướng dẫn các phần setup sau

**Tất cả các mục dưới đây là kế hoạch, chưa được triển khai trong starter.** FE và BE hiện tại chạy độc lập với chúng. Không cần cài toàn bộ cùng lúc.

## 1. Database — Supabase khi bắt đầu lưu dự án

Chốt schema và quy tắc ID/revision cùng cả nhóm. Sau đó tạo một Supabase project dùng chung cho dev. Supabase cung cấp PostgreSQL và Storage; không dùng Docker hoặc PostgreSQL local cho môi trường chính của nhóm. Xem chi tiết ở [SUPABASE_SETUP.md](SUPABASE_SETUP.md).

Các bước dự kiến:

1. Thêm `DATABASE_URL`, `SUPABASE_URL`, `SUPABASE_SERVICE_ROLE_KEY` và bucket vào `backend/.env.example`; giữ giá trị thật ở `backend/.env` bị Git bỏ qua.
2. Thêm driver `pgx` vào Go; kết nối bằng connection string Session pooler của Supabase, có timeout và giới hạn pool.
3. Tạo thư mục `backend/db/migrations` và `db/queries` khi bắt đầu có SQL thật.
4. Dùng Goose quản lý migration; dùng sqlc sinh lớp truy vấn từ SQL sau khi thống nhất công cụ/phiên bản.
5. Tạo một luồng mẫu create/list project, kiểm tra dữ liệu còn sau khi restart API.
6. Thêm kiểm tra readiness cho Supabase riêng với `/api/healthz`. Health hiện tại chỉ xác nhận Go đang chạy.

Phải thống nhất lệnh migrate và rollback trước khi cả nhóm dùng DB chung. Không tự chạy migration phá dữ liệu khi khởi động server. Bảng/quyền người dùng cần thiết kế trước khi mở ứng dụng ra ngoài local.

## 2. Editor và state — khi bắt đầu canvas

- Fabric.js cho text/shape/image; thử tiếng Việt và import phía client trước.
- Zustand cho document đang sửa và selection, nếu React state hiện tại chưa đủ.
- TanStack Query khi có nhiều API/cache/mutation; không để refetch ghi đè bản nháp chưa lưu.
- shadcn/ui khi nhóm cần các component chung; thống nhất style và cách thêm component.

Trước khi thêm thư viện, chốt DocumentSpec độc lập với canvas library. Tách nội dung chữ/số khỏi hình ảnh. Một thư viện cho một trách nhiệm; không đồng thời thêm nhiều giải pháp state/router/editor.

## 3. Text LLM và GPTi2 — sau khi có hợp đồng dữ liệu

Text LLM chuyển nội dung thành dàn ý và câu lệnh thành thao tác. GPTi2 tạo/sửa minh họa. Cài một adapter dùng chung cho mỗi loại provider.

Các bước: kiểm tra tài liệu API đang áp dụng; tạo env server cho key; định nghĩa request/response; thử một lệnh có ngân sách nhỏ; kiểm tra timeout/lỗi/đầu ra; ghi chi phí; validate trước khi áp dụng.

Không có API key trong biến `NEXT_PUBLIC_*`, source FE hoặc log. Chưa có key thì dùng fixture có nhãn rõ ràng, không báo “AI đã tạo” khi chưa gọi provider thật.

## 4. Worker và lưu ảnh — khi tác vụ kéo dài

Khi PostgreSQL đã có, đánh giá River để xử lý job. Tạo `cmd/worker`, job args và trạng thái nghiệp vụ lúc này, không cần trong starter.

Lưu logical request ID, idempotency key, provider job ID, target ID và base revision. Retry phải đối soát job cũ; không phát sinh yêu cầu tính phí mới chỉ vì timeout. Worker kết quả cũ không được ghi đè document mới.

Định nghĩa AssetStore, dùng Supabase Storage bucket private cho bytes ảnh. Version cũ phải tiếp tục tham chiếu được asset cũ. Không phụ thuộc URL ảnh tạm của provider.

## 5. Biểu đồ, phiên bản và export

Bắt đầu với bar chart và ô số liệu dựng bằng mã từ dữ liệu đã duyệt. Snapshot/operation cần có revision và kiểm tra xung đột. Export PNG trước, PDF sau; phân biệt PDF raster và PDF có text/vector.

## 6. Contract và kiểm tra

Khi có nghiệp vụ đầu tiên, thêm OpenAPI/JSON Schema và fixture chung. TypeScript type không thay thế kiểm tra dữ liệu ở runtime phía Go.

Thêm Vitest cho logic TS cần kiểm tra; Playwright khi có luồng trình duyệt đủ ổn định. Giữ Go test/vet đang có. API AI giả lập trong test phải tách rõ khỏi thử API thật.

## 7. Supabase, CI và triển khai

Không thêm Dockerfile/Compose cho môi trường phát triển. Supabase giữ PostgreSQL và Storage; tài liệu phải chỉ rõ project nào là dev/test, secret nào được dùng và cách backup/export dữ liệu.

CI sau này chạy lint, typecheck, Go test/vet và build; thêm database tạm cho integration test khi cần. Không đưa key AI thật vào build FE. Caddy hoặc reverse proxy khác chỉ cần khi triển khai môi trường chung.

Trước khi host công khai: có xác thực và quyền dự án, quản lý secret Supabase, giới hạn request/chi phí, HTTPS và quy trình backup. Starter hiện tại không phải bản public production.

## Tài liệu chính thức

- [Next.js](https://nextjs.org/docs), [React](https://react.dev/learn)
- [Go](https://go.dev/doc/), [chi](https://github.com/go-chi/chi)
- [PostgreSQL](https://www.postgresql.org/docs/), [pgx](https://github.com/jackc/pgx)
- [sqlc](https://sqlc.dev/), [Goose](https://github.com/pressly/goose)
- [Fabric.js](https://fabricjs.com/docs/), [River](https://riverqueue.com/docs)
- [GPTi2 Store](https://gpti2.store/)

Chọn phiên bản cụ thể và đọc hướng dẫn chính thức tại thời điểm triển khai từng phần. Không xem các công nghệ trong tài liệu này là dependency đã có trong repo.

