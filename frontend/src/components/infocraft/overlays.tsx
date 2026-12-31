import * as Dialog from "@radix-ui/react-dialog";
import { Slot } from "@radix-ui/react-slot";
import { X } from "lucide-react";
import { useId, useState, type ReactElement, type ReactNode } from "react";
import { IconButton } from "./controls";

export type ModalProps = {
  title: string;
  description?: string;
  trigger?: ReactElement;
  children: ReactNode;
  open?: boolean;
  onOpenChange?: (open: boolean) => void;
  closeLabel?: string;
};
function Overlay({
  title,
  description,
  trigger,
  children,
  open,
  onOpenChange,
  closeLabel = "Đóng",
  drawer,
}: ModalProps & { drawer?: boolean }) {
  return (
    <Dialog.Root open={open} onOpenChange={onOpenChange}>
      {trigger && <Dialog.Trigger asChild>{trigger}</Dialog.Trigger>}
      <Dialog.Portal>
        <Dialog.Overlay className="ic ic-backdrop">
          <Dialog.Content
            className={drawer ? "ic-dialog ic-drawer" : "ic-dialog"}
            {...(!description ? { "aria-describedby": undefined } : {})}
          >
            <div className="ic-row">
              <Dialog.Title>{title}</Dialog.Title>
              <Dialog.Close asChild>
                <IconButton compact label={closeLabel}>
                  <X size={18} />
                </IconButton>
              </Dialog.Close>
            </div>
            {description && (
              <Dialog.Description className="ic-note">
                {description}
              </Dialog.Description>
            )}
            {children}
          </Dialog.Content>
        </Dialog.Overlay>
      </Dialog.Portal>
    </Dialog.Root>
  );
}
export function Modal(props: ModalProps) {
  return <Overlay {...props} />;
}
export function Drawer(props: ModalProps) {
  return <Overlay {...props} drawer />;
}

export function Tooltip({
  text,
  children,
}: {
  text: string;
  children: ReactElement;
}) {
  const id = useId();
  const [visible, setVisible] = useState(false);
  return (
    <span
      className="ic-tip"
      onMouseEnter={() => setVisible(true)}
      onMouseLeave={() => setVisible(false)}
      onFocus={() => setVisible(true)}
      onBlur={() => setVisible(false)}
      onKeyDown={(e) => {
        if (visible && e.key === "Escape") {
          e.stopPropagation();
          setVisible(false);
        }
      }}
    >
      <Slot aria-describedby={id}>{children}</Slot>
      <span hidden={!visible} id={id} role="tooltip">
        {text}
      </span>
    </span>
  );
}
