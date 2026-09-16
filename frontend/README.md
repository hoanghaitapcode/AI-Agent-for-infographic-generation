# Frontend — InfoCraft VI

Next.js App Router + React + TypeScript + Tailwind CSS.

Đọc `../README.md` trước. Các lệnh npm chạy trong thư mục `frontend`:

```sh
npm install
npm run dev
```

`src/app` chứa routes; `src/features` chứa các tính năng do 4 thành viên cùng phát triển FE/BE; `src/components` chứa component chung; `src/lib/api` chứa hàm gọi Go API.

`GET /api/healthz` được Next.js rewrite tới `API_INTERNAL_URL` trong `.env.local`. Đây là endpoint duy nhất đã triển khai. Cần chạy Go API trong terminal khác từ `../backend`.

Chưa có canvas, database hoặc AI. Xem `../docs/SETUP_LATER.md` để biết các bước tiếp theo.
