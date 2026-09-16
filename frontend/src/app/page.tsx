import { ApiStatus } from "@/components/api-status";

const features = [
  { person: "TV1", name: "Tạo infographic", path: "generation", description: "Nhập nội dung, dàn ý, template và bản nháp." },
  { person: "TV2", name: "Chỉnh sửa", path: "editor", description: "Canvas, layer, câu lệnh và kiểm soát thay đổi." },
  { person: "TV3", name: "Hình minh họa", path: "images", description: "Yêu cầu sinh ảnh, thư viện asset và tiến độ." },
  { person: "TV4", name: "Dữ liệu & phiên bản", path: "data-versions", description: "Biểu đồ, lịch sử, khôi phục và xuất file." },
];

export default function Home() {
  return <main className="mx-auto max-w-5xl px-6 py-12 md:py-20">
    <header className="mb-12 flex items-center justify-between border-b border-slate-200 pb-5"><span className="text-xl font-bold tracking-tight">InfoCraft <span className="text-emerald-800">VI</span></span><span className="rounded-full bg-emerald-100 px-3 py-1 text-xs font-medium text-emerald-900">Team starter</span></header>
    <p className="text-xs font-semibold uppercase tracking-widest text-emerald-800">Next.js / React + Go</p>
    <h1 className="mt-4 max-w-2xl text-4xl leading-tight font-semibold tracking-tight md:text-5xl">Một nền tảng chung.<br />Bốn tính năng cùng phát triển.</h1>
    <p className="mt-5 max-w-2xl text-base leading-7 text-slate-600">Khung dự án đã sẵn sàng cho nhóm bắt đầu. Mỗi người làm cả giao diện, API và logic tính năng mình phụ trách.</p>
    <ApiStatus />
    <section className="mt-10 grid gap-4 sm:grid-cols-2">{features.map((feature) => <article key={feature.person} className="rounded-2xl border border-slate-200 p-6"><p className="text-xs font-semibold text-emerald-800">{feature.person} · Chưa triển khai</p><h2 className="mt-3 text-lg font-semibold">{feature.name}</h2><p className="mt-2 text-sm leading-6 text-slate-600">{feature.description}</p><p className="mt-4 font-mono text-xs text-slate-500">src/features/{feature.path}</p></article>)}</section>
    <footer className="mt-10 border-t border-slate-200 pt-5 text-sm leading-6 text-slate-500">Bắt đầu từ README.md ở thư mục gốc. Database, AI, worker và triển khai hạ tầng được hướng dẫn trong docs/SETUP_LATER.md.</footer>
  </main>;
}
