import type { Analysis, OutlineDraftContent, OutlinePage } from "./api";

export function copySize(page: OutlinePage) {
  const length = (text: string) => Array.from(text || "").length;
  return length(page.title) + page.sections.reduce((sum, section) =>
    sum + length(section.heading) + length(section.text) +
    [...section.textLabels ?? [], ...section.dialogues ?? []]
      .reduce((total, item) => total + length(item.text), 0), 0);
}

export function reviewCoverage(analysis: Analysis, draft: OutlineDraftContent) {
  const sections = draft.pages.flatMap((page, index) =>
    page.sections.map((section, position) => ({
      page: index + 1, section, position: position + 1,
      items: [...section.textLabels ?? [], ...section.dialogues ?? []],
    })));
  const required = analysis.units.filter(unit => unit.priority === "required").map(unit => {
    const locations = sections.filter(({ section, items }) =>
      section.unitIds.includes(unit.id) || items.some(item => item.unitIds.includes(unit.id)));
    const matches = locations.flatMap(({items}) => items.filter(item => item.unitIds.includes(unit.id)));
    const present = matches.some(item => item.origin !== "ai_enriched" && item.evidence?.length &&
      (unit.facts?.length ? unit.facts.every(fact => item.text.includes(fact.literal)) :
        item.origin === "source" || item.text.includes(unit.text)));
    const missing = (unit.facts ?? []).filter(fact => !matches.some(item => item.text.includes(fact.literal)));
    return {unit, locations, present, missing};
  });
  const notes = (draft.brief?.mustKeepNotes ?? []).map(note => note.trim()).filter(Boolean).filter(note =>
    !analysis.units.some(unit => unit.mustKeepIndexes?.some(index =>
      analysis.evaluation?.brief.mustKeepNotes?.[index] === note)));
  const lines = sections.flatMap(section => section.items);
  const pending = notes.flatMap(note => {
    const hasQuote = (quote: string) => quote.includes(note);
    const cited = lines.filter(item => item.evidence?.some(ev => hasQuote(ev.quote)));
    if (cited.some(item => item.text.includes(note))) return [];
    const sourced = cited.length > 0 || analysis.units.some(unit => unit.evidence?.some(ev => hasQuote(ev.quote)));
    const custom = !sourced && lines.some(item => item.origin === "user_edited" && item.text.includes(note));
    return [{note, sourced, custom}];
  });
  return {required, pending};
}
