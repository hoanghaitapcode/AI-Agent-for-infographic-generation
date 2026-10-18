import type { ReactNode } from "react";
import { HomeLayout } from "@/components/layouts/HomeLayout";

export default function WorkspaceLayout({ children }: { children: ReactNode }) {
  return <HomeLayout>{children}</HomeLayout>;
}
