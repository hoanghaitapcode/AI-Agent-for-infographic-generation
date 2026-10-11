"use client";

import { useState, type ComponentProps } from "react";
import { useTranslations } from "next-intl";
import { Eye, EyeOff } from "lucide-react";
import { Input } from "@/components/ui/input";
import { Button } from "@/components/ui/button";

export function PasswordInput({ label, ...props }: ComponentProps<typeof Input> & { label: string }) {
  const t = useTranslations("auth");
  const [visible, setVisible] = useState(false);
  return (
    <div className="relative">
      <Input {...props} type={visible ? "text" : "password"} className="pr-12" />
      <Button
        type="button" size="icon" variant="ghost"
        className="absolute right-1 top-0.5 text-muted-foreground hover:bg-transparent hover:text-foreground"
        aria-label={t(visible ? "hidePassword" : "showPassword", { label: label.toLowerCase() })}
        aria-pressed={visible} aria-controls={props.id}
        disabled={props.disabled}
        onClick={() => setVisible(current => !current)}
      >
        {visible ? <EyeOff /> : <Eye />}
      </Button>
    </div>
  );
}
