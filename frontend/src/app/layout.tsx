import type { Metadata } from "next";
import { Noto_Sans } from "next/font/google";
import "./globals.css";

// Cấu hình font Noto Sans tiếng Việt
const notoSans = Noto_Sans({ subsets: ["vietnamese"], weight: ["400", "600"] });

export const metadata: Metadata = {
  title: "InfoCraft VI | Team starter",
  description: "Khung Next.js/React và Go dành cho nhóm 4 người",
};

export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return (
    <html lang="vi">
      <body className={notoSans.className}>{children}</body>
    </html>
  );
}
