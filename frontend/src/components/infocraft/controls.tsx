import { useId, type ComponentProps, type ReactNode } from "react";
import clsx from "clsx";
import { Paperclip } from "lucide-react";

export function InfoCraftUI({ className, ...props }: ComponentProps<"div">) {
  return <div {...props} className={clsx("ic", className)} />;
}

export type ButtonProps = ComponentProps<"button"> & {
  variant?: "primary" | "secondary" | "ghost";
  compact?: boolean;
  loading?: boolean;
};
export function Button({
  type = "button",
  variant = "primary",
  compact,
  loading,
  disabled,
  className,
  ...props
}: ButtonProps) {
  return (
    <button
      {...props}
      type={type}
      disabled={disabled || loading}
      aria-busy={loading || undefined}
      className={clsx(
        "ic-button",
        variant !== "primary" && "ic-" + variant,
        compact && "ic-compact",
        className,
      )}
    />
  );
}
export function IconButton({
  label,
  className,
  ...props
}: ButtonProps & { label: string }) {
  return (
    <Button
      variant="ghost"
      {...props}
      aria-label={label}
      className={clsx("ic-icon", className)}
    />
  );
}

type FieldProps = { label: ReactNode; hint?: string; error?: string };
function useField<
  T extends FieldProps & {
    id?: string;
    className?: string;
    "aria-describedby"?: string;
    "aria-invalid"?: ComponentProps<"input">["aria-invalid"];
  },
>(props: T) {
  const fallback = useId();
  const { label, hint, error, id = fallback, className, ...rest } = props;
  const note = error || hint;
  const control = {
    ...rest,
    id,
    className: clsx("ic-input", className),
    "aria-invalid": error ? true : props["aria-invalid"],
    "aria-describedby":
      clsx(props["aria-describedby"], note && id + "-note") || undefined,
  };
  function wrap(child: ReactNode) {
    return (
      <div className="ic-field">
        <label htmlFor={id}>{label}</label>
        {child}
        {note && (
          <span
            id={id + "-note"}
            role={error ? "alert" : undefined}
            className={error ? "ic-error" : "ic-note"}
          >
            {note}
          </span>
        )}
      </div>
    );
  }
  return { control, wrap };
}
export function Input(props: ComponentProps<"input"> & FieldProps) {
  const { control, wrap } = useField(props);
  return wrap(<input {...control} />);
}
export function Textarea(props: ComponentProps<"textarea"> & FieldProps) {
  const { control, wrap } = useField(props);
  return wrap(<textarea rows={4} {...control} />);
}
export function Select(props: ComponentProps<"select"> & FieldProps) {
  const { control, wrap } = useField(props);
  return wrap(<select {...control} />);
}
export function Switch({
  label,
  ...props
}: Omit<ComponentProps<"input">, "type" | "role"> & { label: ReactNode }) {
  return (
    <label className="ic-switch">
      <input {...props} type="checkbox" role="switch" />
      {label}
    </label>
  );
}
export function Disclosure({
  summary,
  children,
  className,
  ...props
}: ComponentProps<"details"> & { summary: ReactNode }) {
  return (
    <details {...props} className={clsx("ic-disclosure", className)}>
      <summary>{summary}</summary>
      {children}
    </details>
  );
}
export function FileUploader({
  label = "Đính kèm",
  onFiles,
  disabled,
  accept,
  multiple = true,
}: {
  label?: string;
  onFiles: (files: File[]) => void;
  disabled?: boolean;
  accept?: string;
  multiple?: boolean;
}) {
  return (
    <label
      className={clsx(
        "ic-button ic-secondary ic-compact ic-upload",
        disabled && "ic-unavailable",
      )}
    >
      <Paperclip aria-hidden size={16} />
      {label}
      <input
        type="file"
        disabled={disabled}
        accept={accept}
        multiple={multiple}
        onChange={(event) => {
          const files = Array.from(event.currentTarget.files ?? []);
          event.currentTarget.value = "";
          if (files.length) onFiles(files);
        }}
      />
    </label>
  );
}
