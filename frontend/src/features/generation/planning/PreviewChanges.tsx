import { EvidenceQuotes } from "./EvidenceQuotes";
import { useState } from "react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { promptLength } from "@/lib/constants/generation";
import type { OutlinePreview } from "./api";
import type { usePlanning } from "./usePlanning";

type Props = {
  count: number;
  preview: ReturnType<typeof usePlanning>["preview"];
  apply: ReturnType<typeof usePlanning>["updateOutlineDraft"];
  busy: boolean;
};

export function PreviewChanges({count, preview, apply, busy}: Props) {
  const t = useTranslations("generation.guided");
  const [pages, setPages] = useState(count);
  const [text, setText] = useState("");
  const [result, setResult] = useState<OutlinePreview>();
  const [selected, setSelected] = useState<string[]>([]);
  const tooLong = promptLength(text) > 50000;

  async function refresh(ids: string[]) {
    const response = await preview(pages, text, ids);
    if (response) {
      setSelected(ids);
      setResult(response);
    }
  }

  function cancel() {
    setResult(undefined);
    setSelected([]);
    setText("");
    setPages(count);
  }

  return <details>
    <summary className="cursor-pointer text-sm font-medium">{t("previewTitle")}</summary>
    <fieldset className="mt-3 grid min-w-0 gap-3 text-sm" disabled={busy}>
      <label>{t("pages")} <select value={pages} className="rounded border bg-background p-1"
        onChange={event => {setPages(Number(event.target.value)); setResult(undefined);}}>
        {[1,2,3,4,5].map(number => <option key={number}>{number}</option>)}
      </select></label>
      <label className="grid gap-1">{t("additional")}
        <textarea rows={3} value={text} className="w-full rounded border p-2" aria-invalid={tooLong}
          onChange={event => {setText(event.target.value); setResult(undefined);}} />
      </label>
      {tooLong && <p role="alert">{t("sourceLimit")}</p>}
      {!result && <Button variant="outline" disabled={tooLong || (pages === count && !text.trim())}
        onClick={() => void refresh([])}>{t("preview")}</Button>}
      {result && <>
        {result.suggestions.length === 0 && text.trim() && <p>{t("noChanges")}</p>}
        {result.suggestions.map(item => <label className="flex items-start gap-2" key={item.id}>
          <input type="checkbox" checked={item.unitIds.every(id => selected.includes(id))}
            onChange={event => void refresh(event.target.checked ? [...selected, ...item.unitIds] :
              selected.filter(id => !item.unitIds.includes(id)))} />
          <span>{item.text}<EvidenceQuotes item={item} /></span>
        </label>)}
        {result.content.pages.map((page,index) => <div key={page.id}>
          <strong>{index + 1}. {page.title}</strong>
          {page.sections.map(section => <p key={section.id}>
            {[section.heading, ...section.textLabels?.map(item => item.text) ?? [], ...section.dialogues?.map(item => item.text) ?? []].filter(Boolean).join(" · ")}
          </p>)}
        </div>)}
        {result.issues?.map((issue,index) => <p role="status" key={index}>{issue.message}</p>)}
        <Button disabled={pages === count && selected.length === 0} onClick={() => apply(result.content)}>{t("apply")}</Button>
      </>}
      <Button variant="ghost" onClick={cancel}>{t("cancel")}</Button>
    </fieldset>
  </details>;
}
