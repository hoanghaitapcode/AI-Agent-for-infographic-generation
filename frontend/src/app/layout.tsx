import type { Metadata } from "next";
import "./globals.css";
export const metadata: Metadata = {
  title: "InfoCraft VI | Team starter",
  description: "Khung Next.js/React và Go dành cho nhóm 4 người",
};
export default function RootLayout({ children }: Readonly<{ children: React.ReactNode }>) {
  return <html lang="vi"><body>{children}</body></html>;
}
