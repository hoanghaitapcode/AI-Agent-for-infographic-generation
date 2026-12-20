import type { Analysis, OutlineDraftContent, OutlinePage, PrintItem, OutlineSection } from "./api";

export function sectionItems(section: OutlineSection) {
  return [...section.textLabels ?? [], ...section.dialogues ?? []];
}

export function copySize(page: OutlinePage) {
  const length = (text: string) => Array.from(text || "").length;
  return length(page.title) + page.sections.reduce((sum, section) =>
    sum + length(section.heading) + length(section.text) +
    sectionItems(section)
      .reduce((total, item) => total + length(item.text), 0), 0);
}

export function reviewCoverage(analysis: Analysis, draft: OutlineDraftContent) {
  const sections = draft.pages.flatMap((page, index) =>
    page.sections.map((section, position) => ({
      page: index + 1, section, position: position + 1,
      items: sectionItems(section),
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
  const originals = draft.sourceItems ?? [];
  const deleted = originals.filter(original => !lines.some(line => line.id === original.id));
  const reviewedNotes = notes.map(note => {
    const cites = (item: PrintItem) => item.evidence?.some(ev => ev.quote.includes(note));
    const evidence = [...originals, ...lines, ...analysis.units].flatMap(item => item.evidence ?? [])
      .filter((ev, i, all) => ev.quote.includes(note) && all.findIndex(other =>
        other.sourceId === ev.sourceId && other.start === ev.start && other.end === ev.end) === i);
    const sourced = evidence.length > 0;
    const present = lines.some(item => cites(item) && item.text.includes(note));
    const locations = sections.filter(({items}) => items.some(item =>
      sourced ? cites(item) && (!present || item.text.includes(note)) :
        item.origin === "user_edited" && item.text.includes(note)));
    const custom = !sourced && locations.length > 0;
    const restore = deleted.find(item => cites(item) && item.text.includes(note));
    return {note, sourced, custom, present, locations, evidence, restore};
  });
  return {required, deleted, notes: reviewedNotes, pending: reviewedNotes.filter(row => !row.present)};
}

export function restoreLine(draft: OutlineDraftContent, item: PrintItem): OutlineDraftContent {
  const section = {id:crypto.randomUUID(), heading:"", text:"", unitIds:[], preservedFactIds:[],
    origin:"user_edited" as const, textLabels:[item]};
  const target = Math.max(0, draft.pages.findIndex(page => !page.sections.length));
  return {...draft, pages:draft.pages.map((page, i) => i === target ?
    {...page, sections:[...page.sections, section]} : page)};
}