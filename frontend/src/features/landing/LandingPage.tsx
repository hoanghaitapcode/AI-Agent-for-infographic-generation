"use client";

import { useTranslations } from "next-intl";
import { LanguageSwitcher } from "@/components/LanguageSwitcher";
import { ThemeSwitcher } from "@/components/ThemeSwitcher";

import Link from "next/link";
import { useState } from "react";
import { ArrowDown, ArrowRight, Check, CheckCheck, ChevronRight, FileText, Layers3, Menu, MousePointer2, MoveUpRight, Palette, Play, ShieldCheck, Sparkles, WandSparkles } from "lucide-react";
import { Button } from "@/components/ui/button";
import { Accordion, AccordionContent, AccordionItem, AccordionTrigger } from "@/components/ui/accordion";
import { Sheet, SheetClose, SheetContent, SheetDescription, SheetTitle, SheetTrigger } from "@/components/ui/sheet";
import styles from "./landing.module.css";

function Brand() {
  const t = useTranslations();
  return <Link href="/" className={styles.brand} aria-label={t("common.home")}><span className={styles.brandIcon}><Layers3 size={22} strokeWidth={2.3} /></span><span>InfoCraft<span className={styles.brandVi}> VI</span></span></Link>;
}

function Infographic({ type, compact = false }: { type: "process" | "data" | "tips" | "timeline"; compact?: boolean }) {
  const t = useTranslations();
  return <div className={`${styles.infographic} ${styles[type]} ${compact ? styles.compact : ""}`}>
    <span className={styles.posterEyebrow}>{t("landing.posterEyebrow")}</span>
    {type === "process" && <><h3>{t("landing.smallIdea")}<br />{t("landing.bigImpact")}</h3><p>{t("landing.firstStep")}</p><div className={styles.processSteps}>{[t("common.discover"), t("common.connect"), t("common.design")].map((step, index) => <div key={step}><span>0{index + 1}</span><strong>{step}</strong><ArrowDown size={15} /></div>)}</div><div className={styles.posterFooter}>{t("landing.simplify")} <MoveUpRight size={17} /></div></>}
    {type === "data" && <><h3>{t("landing.dataHas")}<br />{t("landing.story")}</h3><p>{t("landing.perspectives")}</p><div className={styles.dataGraphic}><div className={styles.donut}><span>68<small>%</small></span></div><div className={styles.legend}><span><i />{t("landing.idea")}</span><span><i />{t("landing.action")}</span></div></div><div className={styles.bars}>{[42, 66, 53, 86, 100].map((height, i) => <div key={i} style={{ height: `${height}%` }}><span>0{i + 1}</span></div>)}</div><div className={styles.posterFooter}>{t("landing.exampleData")}</div></>}
    {type === "tips" && <><h3>{t("landing.greenLife")}<br />{t("landing.smallThings")}</h3><div className={styles.leafArt}><span /><span /><span /><span /></div><div className={styles.tipList}>{[t("landing.waterBottle"), t("landing.reuse"), t("landing.walk")].map((tip, i) => <div key={tip}><span>0{i + 1}</span>{tip}</div>)}</div><div className={styles.posterFooter}>{t("landing.goodHabit")}</div></>}
    {type === "timeline" && <><h3>{t("landing.journey")}<br />{t("landing.milestones")}</h3><p>{t("landing.trackProgress")}</p><div className={styles.timelineArt}>{[{ year: "01", title: t("common.start"), text: t("landing.askQuestions") }, { year: "02", title: t("landing.experiment"), text: t("landing.newWay") }, { year: "03", title: t("landing.breakthrough"), text: t("landing.tellStory") }].map(item => <div key={item.year}><span>{item.year}</span><section><strong>{item.title}</strong><p>{item.text}</p></section></div>)}</div><div className={styles.posterFooter}>{t("landing.meaningfulMilestones")} <MoveUpRight size={17} /></div></>}
  </div>;
}

function EditorPreview() {
  const t = useTranslations();
  return <div className={styles.preview} aria-label={t("landing.previewLabel")}>
    <div className={styles.previewTop}><div className={styles.windowDots}><i /><i /><i /></div><span>{t("landing.workspace")}</span><span className={styles.saved}><CheckCheck size={13} /> {t("landing.preview")}</span></div>
    <div className={styles.previewBody}><div className={styles.previewTools}><MousePointer2 /><Layers3 /><FileText /><Palette /></div><div className={styles.previewCanvas}><Infographic type="process" compact /><span className={styles.selectionCorner} /><span className={styles.cursor}><MousePointer2 size={17} fill="currentColor" />{t("landing.you")}</span></div><div className={styles.previewInspector}><span className={styles.inspectorHeading}>{t("landing.edit")}</span><div><span>{t("landing.title")}</span><p>{t("landing.smallIdea")}<br />{t("landing.bigImpact")}</p></div><div><span>{t("landing.palette")}</span><div className={styles.swatches}><i /><i /><i /></div></div><div className={styles.previewChat}><Sparkles size={16} /><strong>{t("landing.newPerspective")}</strong><p>{t("landing.yourWay")}</p></div></div></div>
    <div className={styles.previewBottom}><span><span className={styles.liveDot} /> {t("common.structured")}</span><span>{t("landing.vietnamesePreview")}</span></div>
    <div className={styles.floatingNote}><span><Check size={18} /></span><div><strong>{t("landing.details")}</strong><small>{t("landing.selectEditTell")}</small></div></div>
  </div>;
}

export function LandingPage() {
  const t = useTranslations();
  const navigation = [{ href: "#features", label: t("common.features") }, { href: "#templates", label: t("common.templates") }, { href: "#workflow", label: t("common.workflow") }];
  const samples = [
    { type: "process", category: t("landing.process"), title: t("landing.processTitle"), color: "mint" },
    { type: "data", category: t("landing.data"), title: t("landing.dataTitle"), color: "blue" },
    { type: "tips", category: t("landing.tips"), title: t("landing.tipsTitle"), color: "peach" },
    { type: "timeline", category: t("landing.timeline"), title: t("landing.timelineTitle"), color: "lilac" },
  ] as const;

  const [menuOpen, setMenuOpen] = useState(false);
  const [filter, setFilter] = useState("all");
  const visibleSamples = filter === "all" ? samples : samples.filter(sample => sample.type === filter);
  return <div className={styles.landing}>
    <a href="#main" className={styles.skipLink}>{t("landing.skip")}</a>
    <header className={styles.header}><div className={styles.headerInner}><Brand /><nav aria-label={t("landing.mainNav")} className={styles.desktopNav}>{navigation.map(item => <a key={item.href} href={item.href}>{item.label}</a>)}</nav><div className={styles.headerActions}><LanguageSwitcher /><ThemeSwitcher /><Button asChild variant="ghost" className={styles.login}><Link href="/login">{t("common.login")}</Link></Button><Button asChild size="sm" className={styles.headerCta}><Link href="/register">{t("common.start")} <ArrowRight /></Link></Button><Sheet open={menuOpen} onOpenChange={setMenuOpen}><SheetTrigger asChild><Button variant="ghost" size="icon" className={styles.mobileMenu} aria-label={t("landing.openMenu")}><Menu /></Button></SheetTrigger><SheetContent><SheetTitle className="text-xl font-bold">InfoCraft VI</SheetTitle><SheetDescription className="text-sm text-muted-foreground">{t("landing.mobileDescription")}</SheetDescription><nav aria-label={t("landing.mobileNav")} className="flex flex-col gap-2">{navigation.map(item => <SheetClose asChild key={item.href}><a className="rounded-lg px-3 py-3 hover:bg-accent focus-visible:outline-none focus-visible:ring-2 focus-visible:ring-ring" href={item.href}>{item.label}</a></SheetClose>)}<SheetClose asChild><Link className="rounded-lg px-3 py-3 hover:bg-accent" href="/login">{t("common.login")}</Link></SheetClose></nav><Button asChild><Link href="/register">{t("common.create")} <ArrowRight /></Link></Button></SheetContent></Sheet></div></div></header>
    <main id="main">
      <section className={`${styles.container} ${styles.hero}`}>
        <div className={styles.heroCopy}><div className={styles.eyebrow}><span className={styles.liveDot} /> {t("landing.eyebrow")}</div><h1>{t("landing.yourIdea")}<br />{t("landing.aStory")}<br /><span>{t("landing.visualStory")}</span></h1><p>{t("landing.heroDescription")}</p><div className={styles.heroButtons}><Button asChild size="lg"><Link href="/register">{t("common.create")} <ArrowRight /></Link></Button><Button asChild size="lg" variant="outline"><Link href="/editor-demo"><Play size={16} /> {t("common.demo")}</Link></Button></div><div className={styles.heroChecks}><span><Check size={15} /> {t("common.structured")}</span><span><Check size={15} /> {t("landing.forVietnamese")}</span></div></div>
        <div className={styles.heroVisual}><div className={styles.visualGlow} /><EditorPreview /><p className={styles.previewCaption}>{t("landing.illustration")} <Link href="/editor-demo">{t("landing.tryDemo")} <ArrowRight size={12} /></Link></p></div>
      </section>
      <div className={`${styles.container} ${styles.useCases}`}><span>{t("landing.allStories")}</span><div><span><FileText size={17} /> {t("landing.lessons")}</span><span><Layers3 size={17} /> {t("landing.reports")}</span><span><WandSparkles size={17} /> {t("landing.inspiration")}</span></div></div>
      <section id="templates" className={`${styles.container} ${styles.section}`}><div className={styles.sectionHeading}><div><span className={styles.sectionLabel}>{t("landing.inspirationLabel")}</span><h2>{t("landing.goodContent")}<br />{t("landing.beautifulDesign")}</h2></div><p>{t("landing.processToData")}<br />{t("landing.exploreFormats")}</p></div><div className={styles.filterRow} role="group" aria-label={t("landing.filter")}>{["all", "process", "data", "tips", "timeline"].map(item => <Button key={item} variant={filter === item ? "secondary" : "ghost"} size="sm" aria-pressed={filter === item} onClick={() => setFilter(item)}>{t(`landing.${item}`)}</Button>)}</div><div className={styles.sampleGrid}>{visibleSamples.map(sample => <article key={sample.type} className={styles.sampleCard}><Infographic type={sample.type} /><div className={styles.sampleMeta}><div><span>{sample.category}</span><h3>{sample.title}</h3></div><MoveUpRight size={18} aria-hidden="true" /></div></article>)}</div><p className={styles.sampleNotice}>{t("landing.sampleNotice")}</p></section>
      <section id="features" className={styles.featureSection}><div className={styles.container}><div className={styles.sectionHeading}><div><span className={styles.sectionLabel}>{t("landing.purposeful")}</span><h2>{t("landing.beautifulForm")}<br />{t("landing.clearContent")}</h2></div><p>{t("landing.aim")}<br />{t("landing.understandEditOwn")}</p></div><div className={styles.featureGrid}>{[{ icon: FileText, title: t("landing.vietnameseFirst"), text: t("landing.vietnameseFirstText") }, { icon: Layers3, title: t("landing.structuredParts"), text: t("landing.structuredPartsText") }, { icon: MousePointer2, title: t("landing.refine"), text: t("landing.refineText") }, { icon: ShieldCheck, title: t("landing.control"), text: t("landing.controlText") }].map(({ icon: Icon, title, text }) => <article key={title} className={styles.featureCard}><span className={styles.featureIcon}><Icon size={23} /></span><h3>{title}</h3><p>{text}</p></article>)}</div></div></section>
      <section id="workflow" className={`${styles.container} ${styles.section}`}><div className={styles.workflowHeading}><span className={styles.sectionLabel}>{t("landing.workflowLabel")}</span><h2>{t("landing.wordsToStory")}</h2><p>{t("landing.clearSteps")}</p></div><div className={styles.workflowGrid}>{[{ number: "01", title: t("landing.startContent"), text: t("landing.startContentText"), icon: FileText }, { number: "02", title: t("landing.findVoice"), text: t("landing.findVoiceText"), icon: Palette }, { number: "03", title: t("landing.finish"), text: t("landing.finishText"), icon: WandSparkles }].map(({ number, title, text, icon: Icon }) => <article className={styles.workflowCard} key={number}><div><span>{number}</span><Icon size={24} /></div><h3>{title}</h3><p>{text}</p></article>)}</div><div className={styles.workflowLink}><Link href="/editor-demo">{t("landing.tryEditing")} <ArrowRight size={16} /></Link></div></section>
      <section className={`${styles.container} ${styles.faqSection}`}><div><span className={styles.sectionLabel}>{t("landing.faqLabel")}</span><h2>{t("landing.before")}<br />{t("landing.begin")}</h2><p>{t("landing.about")}</p></div><Accordion type="single" collapsible className={styles.faq}>{[{ q: t("landing.faqWho"), a: t("landing.faqWhoAnswer") }, { q: t("landing.faqTry"), a: t("landing.faqTryAnswer") }, { q: t("landing.faqAI"), a: t("landing.faqAIAnswer") }, { q: t("landing.faqDesign"), a: t("landing.faqDesignAnswer") }].map((item, index) => <AccordionItem key={item.q} value={`faq-${index}`}><AccordionTrigger>{item.q}</AccordionTrigger><AccordionContent>{item.a}</AccordionContent></AccordionItem>)}</Accordion></section>
      <section className={`${styles.container} ${styles.ctaSection}`}><span className={styles.ctaSpark}><Sparkles size={28} /></span><span className={styles.sectionLabel}>{t("landing.nextStory")}</span><h2>{t("landing.seeIdeas")}</h2><p>{t("landing.ctaDescription")}</p><Button asChild size="lg"><Link href="/register">{t("landing.startInfocraft")} <ArrowRight /></Link></Button><Link href="/editor-demo" className={styles.ctaDemo}>{t("landing.demoFirst")} <ChevronRight size={15} /></Link></section>
    </main><footer className={styles.footer}><div className={styles.container}><Brand /><p>© {new Date().getFullYear()} {t("landing.footer")}</p><nav aria-label={t("landing.footerNav")}><a href="#templates">{t("common.templates")}</a><a href="#features">{t("common.features")}</a><Link href="/login">{t("common.login")}</Link></nav></div></footer>
  </div>;
}
