"use client";

import { MotionConfig } from "motion/react";
import { useTranslations } from "next-intl";
import { LandingHeader } from "./components/LandingHeader";
import { LandingHero } from "./components/LandingHero";
import { FeatureHighlights, WorkflowSection } from "./components/LandingFeatures";
import { TemplateGallery } from "./components/TemplateGallery";
import { LandingClosing, LandingFooter } from "./components/LandingClosing";
import styles from "./landing.module.css";

export function LandingPage() {
  const t = useTranslations("landing");
  return <MotionConfig reducedMotion="user"><div className={`landing-theme ${styles.landing}`}>
    <a href="#main" className={styles.skipLink}>{t("skip")}</a>
    <LandingHeader />
    <main id="main">
      <LandingHero />
      <FeatureHighlights />
      <TemplateGallery />
      <WorkflowSection />
      <LandingClosing />
    </main>
    <LandingFooter />
  </div></MotionConfig>;
}
