import type { PrintItem } from "./api";

export function EvidenceQuotes({item}: {item: PrintItem}) {
  return item.evidence?.map((ev, index) =>
    <span key={index} className="block break-all text-xs text-muted-foreground">
      <q>{ev.quote}</q> · {ev.sourceId} [{ev.start}–{ev.end})
    </span>);
}
