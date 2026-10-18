import { useTranslations } from "next-intl";
import { Sparkles } from "lucide-react";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { Brand } from "@/components/common/Brand";
import { Reveal } from "@/components/common/Reveal";
import { SectionHeading } from "@/components/common/SectionHeading";
import { ActionLink } from "@/components/common/ActionLink";
import { ROUTES } from "@/lib/constants/routes";
import { FAQ_ITEMS, LANDING_NAV } from "../constants";
import styles from "../landing.module.css";

export function LandingClosing() {
  const t = useTranslations();
  return <>
    <section className={`${styles.container} ${styles.faqSection}`}>
      <Reveal><SectionHeading eyebrow={t("landing.faqLabel")} title={t("landing.redesign.faq.title")} description={t("landing.redesign.faq.description")} /></Reveal>
      <Accordion type="single" collapsible>{FAQ_ITEMS.map(key => <AccordionItem key={key} value={key}>
        <AccordionTrigger>{t(`landing.redesign.faq.${key}.question`)}</AccordionTrigger>
        <AccordionContent>{t(`landing.redesign.faq.${key}.answer`)}</AccordionContent>
      </AccordionItem>)}</Accordion>
    </section>
    <section className={`${styles.container} ${styles.ctaSection}`}>
      <Reveal><span className={styles.ctaIcon}><Sparkles size={24} /></span><h2>{t("landing.redesign.cta.title")}</h2><p>{t("landing.redesign.cta.description")}</p>
        <div className="mt-6 flex flex-wrap justify-center gap-3"><ActionLink href="#start">{t("landing.redesign.cta.action")}</ActionLink><ActionLink href={ROUTES.editorDemo} variant="outline">{t("landing.redesign.tryDemo")}</ActionLink></div>
      </Reveal>
    </section>
  </>;
}

export function LandingFooter() {
  const t = useTranslations();
  return <footer className={styles.footer}><div className={styles.container}>
    <Brand /><p>{t("landing.footer")}</p><nav aria-label={t("landing.footerNav")}>{LANDING_NAV.map(item => <a key={item.href} href={item.href}>{t(`common.${item.label}`)}</a>)}</nav>
  </div></footer>;
}
