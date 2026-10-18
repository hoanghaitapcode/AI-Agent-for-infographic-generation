import Link from "next/link";
import { ArrowRight, LoaderCircle, Sparkles } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import { Reveal } from "@/components/common/Reveal";
import { PROMPT_MAX_LENGTH } from "@/lib/constants/generation";
import { ROUTES } from "@/lib/constants/routes";
import { useLandingStarter } from "../hooks/useLandingStarter";
import { FramePreview } from "./FramePreview";
import styles from "../landing.module.css";

export function LandingHero() {
  const t = useTranslations("landing.redesign");
  const { prompt, setPrompt, pending, error, start } = useLandingStarter();
  return <section className={`${styles.container} ${styles.hero}`} aria-labelledby="hero-title">
    <Reveal className={styles.heroCopy}>
      <p className={styles.eyebrow}><Sparkles size={14} aria-hidden="true" />{t("eyebrow")}</p>
      <h1 id="hero-title">{t("headline")}<br /><span>{t("headlineAccent")}</span></h1>
      <p className={styles.heroDescription}>{t("description")}</p>
      <form id="start" className={styles.promptForm} onSubmit={event => { event.preventDefault(); void start(); }} aria-busy={pending}>
        <label htmlFor="landing-prompt" className="sr-only">{t("promptLabel")}</label>
        <textarea id="landing-prompt" rows={2} maxLength={PROMPT_MAX_LENGTH} required disabled={pending} value={prompt}
          onChange={event => setPrompt(event.target.value)} placeholder={t("promptPlaceholder")} aria-describedby="landing-prompt-help" />
        <div className={styles.promptActions}>
          <span className="text-xs tabular-nums text-muted-foreground">{prompt.length} / {PROMPT_MAX_LENGTH}</span>
          <Button type="submit" disabled={pending || !prompt.trim()}>
            {pending ? <LoaderCircle className="animate-spin motion-reduce:animate-none" /> : <Sparkles />}{pending ? t("opening") : t("create")}
          </Button>
        </div>
      </form>
      <p id="landing-prompt-help" className={styles.promptHelp}>{t("promptHelp")}</p>
      {error && <div role="alert" className="mt-3 text-sm leading-6 text-destructive"><p>{t(error)}</p><Link className="underline underline-offset-4" href={ROUTES.projects}>{t("viewProjects")}</Link></div>}
      <Link href={ROUTES.editorDemo} className={styles.demoLink}>{t("tryDemo")}<ArrowRight size={15} aria-hidden="true" /></Link>
    </Reveal>
    <Reveal className={styles.heroVisual} delay={0.12}><FramePreview /></Reveal>
  </section>;
}
