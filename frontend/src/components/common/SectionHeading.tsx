export function SectionHeading({ eyebrow, title, description, as: Heading = "h2" }: { eyebrow: string; title: string; description?: string; as?: "h1" | "h2" }) {
  return <div className="max-w-2xl">
    <p className="text-xs font-semibold uppercase tracking-[0.16em] text-primary">{eyebrow}</p>
    <Heading className="mt-3 text-2xl font-bold leading-tight tracking-tight sm:text-3xl">{title}</Heading>
    {description && <p className="mt-3 text-sm leading-7 text-muted-foreground">{description}</p>}
  </div>;
}
