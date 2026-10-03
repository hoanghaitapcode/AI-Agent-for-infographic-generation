import Link from "next/link";

export default function ProjectsPage() {
  return <main className="mx-auto max-w-3xl space-y-5 px-6 py-12">
    <h1 className="text-3xl font-semibold">InfoCraft · Dự án</h1>
    <p>Danh sách dự án và đăng nhập đang chờ TV1 bàn giao. Bạn có thể thử editor bằng dữ liệu mẫu.</p>
    <Link className="inline-block rounded bg-emerald-800 px-5 py-3 text-white" href="/editor-demo">Mở demo editor TV2</Link>
    <p className="text-sm text-slate-600">Demo lưu trong trình duyệt; thay đổi chưa lưu sẽ mất khi đóng trang.</p>
  </main>;
}
