import type { Metadata } from "next";
import { MockProvider } from "@/mocks/MockProvider";
import "./globals.css";

export const metadata: Metadata = {
  title: "InfoCraft VI — Kể câu chuyện bằng infographic",
  description: "Biến nội dung tiếng Việt thành infographic có cấu trúc. Khám phá mẫu thiết kế và trải nghiệm chỉnh sửa cùng InfoCraft VI.",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="vi">
      <body><MockProvider>{children}</MockProvider></body>
    </html>
  );
}
