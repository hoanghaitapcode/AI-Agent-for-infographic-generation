import { Metadata } from "next";
import { CanvasDemoView } from "@/features/editor/components/CanvasDemoView";

export const metadata: Metadata = {
  title: "Canvas Host Demo | InfoCraft",
  description: "Trang kiểm thử Canvas Host và Adapter DocumentSpec v1 cho TV2",
};

export default function CanvasDemoPage() {
  return <CanvasDemoView />;
}
