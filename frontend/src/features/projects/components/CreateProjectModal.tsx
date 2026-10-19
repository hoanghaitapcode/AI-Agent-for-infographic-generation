"use client";

import { useEffect, useRef, useState, type FormEvent } from "react";
import { useRouter } from "next/navigation";
import { useTranslations } from "next-intl";
import { LoaderCircle } from "lucide-react";
import { Modal } from "@/components/common/Modal";
import { Button } from "@/components/ui/button";
import { Input } from "@/components/ui/input";
import { useToast } from "@/components/ui/toast";
import { APIError } from "@/lib/api/client";
import { projectRoute, ROUTES } from "@/lib/constants/routes";
import { REQUEST_TIMEOUT_MS } from "@/lib/constants/generation";
import { createProject } from "../api";
import { PROJECT_NAME_MAX_LENGTH } from "../constants";
import type { CreateProjectModalProps } from "../types";

export type { CreateProjectModalProps } from "../types";

export function CreateProjectModal({ isOpen, onClose, onCreated }: CreateProjectModalProps) {
  const t = useTranslations("projects");
  const router = useRouter();
  const notify = useToast();
  const [name, setName] = useState("");
  const [pending, setPending] = useState(false);
  const [failed, setFailed] = useState(false);
  const request = useRef<AbortController | null>(null);
  const mounted = useRef(false);
  useEffect(() => {
    mounted.current = true;
    return () => { mounted.current = false; };
  }, []);
  async function submit(event: FormEvent) {
    event.preventDefault();
    if (request.current || !name.trim()) return;
    const controller = new AbortController();
    request.current = controller;
    const timer = setTimeout(() => controller.abort("timeout"), REQUEST_TIMEOUT_MS);
    setPending(true); setFailed(false);
    try {
      const result = await createProject(name.trim(), controller.signal);
      if (!mounted.current) return;
      controller.signal.throwIfAborted();
      notify({ id: "project-create", kind: "success", message: "projects.dashboard.created" });
      setName(""); onClose(); onCreated?.(); router.push(projectRoute(result.project.id));
    } catch (cause) {
      if (!mounted.current) return;
      if (cause instanceof APIError && cause.status === 401) router.replace(`${ROUTES.login}?next=${encodeURIComponent(ROUTES.projects)}`);
      else setFailed(true);
    } finally {
      clearTimeout(timer); request.current = null;
      if (mounted.current) setPending(false);
    }
  }
  return <Modal open={isOpen} onOpenChange={open => { if (!open) { setFailed(false); onClose(); } }} title={t("createModalTitle")} description={t("dashboard.createDescription")} busy={pending}>
    <form onSubmit={submit} className="mt-5 space-y-5">
      <div><label htmlFor="project-name-input" className="mb-2 block text-sm font-medium">{t("projectName")}</label>
        <Input id="project-name-input" autoFocus required maxLength={PROJECT_NAME_MAX_LENGTH} disabled={pending} value={name} placeholder={t("projectNamePlaceholder")}
          onChange={event => { setName(event.target.value); setFailed(false); }} aria-describedby={failed ? "project-create-error" : undefined} />
        {failed && <p id="project-create-error" role="alert" className="mt-3 text-sm leading-6 text-destructive">{t("dashboard.createFailed")}</p>}
      </div>
      <div className="flex flex-wrap justify-end gap-3"><Button type="button" variant="outline" disabled={pending} onClick={onClose}>{t("cancel")}</Button>
        <Button type="submit" disabled={pending || !name.trim()}>{pending && <LoaderCircle className="animate-spin motion-reduce:animate-none" />}{pending ? t("creating") : t("create")}</Button>
      </div>
    </form>
  </Modal>;
}
