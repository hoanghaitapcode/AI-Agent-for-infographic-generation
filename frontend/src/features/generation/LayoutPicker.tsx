import { useId } from "react";
import { useLocale } from "next-intl";
import type { ImageLayout } from "@/features/images/api";
import { PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import { layoutSuffix, splitLayout } from "./layoutPrompt";
import styles from "./generation.module.css";

export function LayoutPicker({ layouts, prompt, disabled, onChange }: {
  layouts?: ImageLayout[];
  prompt: string;
  disabled: boolean;
  onChange: (prompt: string) => void;
}) {
  const vi = useLocale() === "vi";
  const fieldId = useId();
  const { text, id } = splitLayout(prompt);
  if (!layouts?.length && !id) return null;
  const available = layouts ?? [];
  const remaining = PROMPT_MAX_LENGTH - text.length;
  const limited = available.some(item => layoutSuffix(item).length > remaining);
  return <div className={styles.destination}>
    <label htmlFor={fieldId}>{vi ? "Bố cục infographic" : "Infographic layout"}</label>
      <select id={fieldId} value={id} disabled={disabled} onChange={event => {
        const layout = available.find(item => item.id === event.target.value);
        onChange(layout ? text + layoutSuffix(layout) : text);
      }}>
        <option value="">{vi ? "Tự do" : "Freeform"}</option>
        {id && !available.some(item => item.id === id) && <option value={id}>{id}</option>}
        {available.map(item => <option key={item.id} value={item.id}
          disabled={layoutSuffix(item).length > remaining}>{vi ? item.vi : item.en}</option>)}
      </select>
    {limited && <p className={styles.fieldHelp}>{vi
      ? "Rút ngắn mô tả để chọn thêm bố cục trong giới hạn 2.000 ký tự."
      : "Shorten the prompt to fit more layouts within 2,000 characters."}</p>}
  </div>;
}
