import { getLocale } from "next-intl/server";
import Link from "next/link";
import { OrderStatus } from "@/features/billing/OrderStatus";

export default async function OrderPage({ params }: { params: Promise<{ id: string }> }) {
  const { id } = await params;
  const vi = (await getLocale()) === "vi";
  return <main className="app-theme grid min-h-dvh place-items-center bg-background p-4 text-foreground">
    <section className="grid w-full max-w-md gap-6 rounded-2xl border bg-card p-6 shadow-sm">
      <h1 className="text-xl font-semibold">InfoCraft · {vi ? "Nạp credit" : "Credit top-up"}</h1>
      <OrderStatus id={id} key={id} />
      <p className="text-sm text-muted-foreground">{vi ? "Bạn có thể đóng tab này để tiếp tục trong Studio." : "Close this tab to continue in Studio."}</p>
      <Link className="text-center font-semibold underline underline-offset-4" href="/projects">{vi ? "Về dự án" : "Go to projects"}</Link>
    </section>
  </main>;
}
