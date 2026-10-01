import { redirect } from "next/navigation";

export default function Home() {
  // Thay vì hiển thị landing page, ta tự động redirect người dùng sang danh sách dự án
  redirect("/projects");
}
