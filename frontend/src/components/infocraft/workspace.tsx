import {
  useSyncExternalStore,
  type ReactNode,
  type ComponentProps,
} from "react";
import { ArrowRight, X } from "lucide-react";
import clsx from "clsx";
import { Button, Switch, IconButton, Textarea } from "./controls";
import { Modal } from "./overlays";

export function Header({
  brand,
  stage = "input",
  children,
  className,
  ...props
}: ComponentProps<"header"> & {
  brand: ReactNode;
  stage?: "input" | "proposal" | "workspace";
}) {
  return (
    <header {...props} className={clsx("ic-bar", className)} data-stage={stage}>
      <strong>{brand}</strong>
      {children}
    </header>
  );
}
export function Sidebar({
  heading,
  children,
  className,
  ...props
}: ComponentProps<"aside"> & { heading: string }) {
  return (
    <aside
      aria-label={heading}
      {...props}
      className={clsx("ic-sidebar", className)}
    >
      <h2>{heading}</h2>
      {children}
    </aside>
  );
}

export type ContentSource = {
  id: string;
  name: string;
  status: "pending" | "ready" | "error";
  confirmed?: boolean;
};
export type ContentComposerProps = {
  value: string;
  onValueChange: (value: string) => void;
  keep: boolean;
  onKeepChange: (keep: boolean) => void;
  onSubmit: () => void;
  sources?: readonly ContentSource[];
  onRemove?: (id: string) => void;
  onReview?: (id: string) => void;
  attachments?: ReactNode;
  webAction?: ReactNode;
  loading?: boolean;
  placeholder?: string;
  submitLabel?: string;
};
export function ContentComposer({
  value,
  onValueChange,
  keep,
  onKeepChange,
  onSubmit,
  sources = [],
  onRemove,
  onReview,
  attachments,
  webAction,
  loading,
  placeholder = "Nhập ý tưởng hoặc dán nội dung của bạn…",
  submitLabel = "Xem đề xuất",
}: ContentComposerProps) {
  const enabled =
    !loading &&
    Boolean(value.trim() || sources.length) &&
    sources.every((s) => s.status === "ready" && (!keep || s.confirmed));
  return (
    <form
      className="ic-composer"
      aria-busy={loading}
      onSubmit={(e) => {
        e.preventDefault();
        if (enabled) onSubmit();
      }}
    >
      <textarea
        aria-label="Nội dung"
        placeholder={placeholder}
        value={value}
        disabled={loading}
        onChange={(e) => onValueChange(e.target.value)}
        onKeyDown={(e) => {
          if (
            e.key === "Enter" &&
            (e.metaKey || e.ctrlKey) &&
            !e.nativeEvent.isComposing
          ) {
            e.preventDefault();
            if (enabled) e.currentTarget.form?.requestSubmit();
          }
        }}
      />
      {sources.map((s) => (
        <div className="ic-source" key={s.id}>
          <span>{s.name}</span>
          {s.status === "pending" ? (
            <span role="status">Đang đọc…</span>
          ) : s.status === "error" ? (
            <span role="alert" className="ic-error">
              Không đọc được nguồn
            </span>
          ) : (
            keep && (
              <Button
                compact
                variant="ghost"
                disabled={!onReview || loading}
                onClick={() => onReview?.(s.id)}
              >
                {s.confirmed ? "Đã xác nhận" : "Xác nhận đoạn"}
              </Button>
            )
          )}
          {onRemove && (
            <IconButton
              compact
              disabled={loading}
              label={"Bỏ " + s.name}
              onClick={() => onRemove(s.id)}
            >
              <X size={16} />
            </IconButton>
          )}
        </div>
      ))}
      <div className="ic-row">
        <fieldset disabled={loading} className="ic-tools">
          {attachments}
          {!keep && webAction}
        </fieldset>
        <Switch
          label="Giữ nguyên nội dung"
          checked={keep}
          disabled={loading}
          onChange={(e) => onKeepChange(e.target.checked)}
        />
        <Button type="submit" disabled={!enabled} loading={loading}>
          {submitLabel}
          <ArrowRight size={16} />
        </Button>
      </div>
    </form>
  );
}

export type Choice = {
  id: string;
  label: string;
  preview?: ReactNode;
  disabled?: boolean;
};
export type PickerProps = {
  label?: string;
  options: readonly Choice[];
  value: string;
  onValueChange: (value: string) => void;
  disabled?: boolean;
};
export function ChoiceGroup({
  label,
  options,
  value,
  onValueChange,
  disabled,
}: PickerProps & { label: string }) {
  return (
    <div role="group" aria-label={label} className="ic-options">
      {options.map((o) => (
        <button
          type="button"
          key={o.id}
          aria-pressed={value === o.id}
          disabled={disabled || o.disabled}
          onClick={() => onValueChange(o.id)}
          className={
            o.preview ? "ic-choice" : "ic-button ic-secondary ic-compact"
          }
        >
          {o.preview}
          {o.label}
        </button>
      ))}
    </div>
  );
}
export function StylePicker(props: PickerProps) {
  return <ChoiceGroup label="Phong cách" {...props} />;
}
export function LayoutPicker(props: PickerProps) {
  return <ChoiceGroup label="Bố cục" {...props} />;
}
export function VersionPanel({ label = "Phiên bản", ...props }: PickerProps) {
  return (
    <Sidebar heading={label}>
      <ChoiceGroup label={label} {...props} />
    </Sidebar>
  );
}

const narrowQuery = "(max-width: 1023px)";
function subscribeToWidth(notify: () => void) {
  const query = window.matchMedia?.(narrowQuery);
  query?.addEventListener("change", notify);
  return () => query?.removeEventListener("change", notify);
}
export function ProposalLayout({
  content,
  preview,
  design,
  previewLabel = "Xem trước",
}: {
  content: ReactNode;
  preview: ReactNode;
  design: ReactNode;
  previewLabel?: string;
}) {
  const narrow = useSyncExternalStore(
    subscribeToWidth,
    () => window.matchMedia?.(narrowQuery).matches ?? false,
    () => false,
  );
  return (
    <div className="ic-proposal">
      <div>{content}</div>
      <div className="ic-preview">{!narrow && preview}</div>
      <div>{design}</div>
      {narrow && (
        <div className="ic-mobile">
          <Modal
            title={previewLabel}
            trigger={<Button variant="secondary">{previewLabel}</Button>}
          >
            {preview}
          </Modal>
        </div>
      )}
    </div>
  );
}
export function AIEditPanel({
  value,
  onValueChange,
  onApply,
  loading,
  label = "Yêu cầu chỉnh sửa",
  applyLabel = "Áp dụng",
}: {
  value: string;
  onValueChange: (v: string) => void;
  onApply: (v: string) => void;
  loading?: boolean;
  label?: string;
  applyLabel?: string;
}) {
  return (
    <div className="ic-edit">
      <Textarea
        label={label}
        value={value}
        disabled={loading}
        onChange={(e) => onValueChange(e.target.value)}
      />
      <Button
        disabled={!value.trim()}
        loading={loading}
        onClick={() => onApply(value.trim())}
      >
        {applyLabel}
      </Button>
    </div>
  );
}
