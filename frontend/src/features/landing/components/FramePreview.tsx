import { useState } from "react";
import { AnimatePresence, motion, useReducedMotion } from "motion/react";
import { Bike, CarFront, Check, ChartNoAxesCombined, Leaf, LockKeyhole, MousePointer2, Sparkles } from "lucide-react";
import { useTranslations } from "next-intl";
import { Button } from "@/components/ui/button";
import styles from "../landing.module.css";

export function FramePreview() {
  const t = useTranslations("landing.redesign.preview");
  const [changed, setChanged] = useState(false);
  const reduced = useReducedMotion();
  return <figure className={styles.previewFigure}>
    <div className={styles.previewStage}>
      <div className={styles.previewHalo} />
      <div className={styles.poster}>
        <div className={styles.posterHeading}><span>INFOCRAFT / VISUAL STORIES</span><h2>{t("title")}</h2><p>{t("subtitle")}</p></div>
        <div className={styles.staticFrame}>
          <span className={styles.frameNumber}>01</span><LockKeyhole size={11} className={styles.frameLock} aria-hidden="true" />
          <div className={styles.chartArt} aria-hidden="true"><span /><span /><span /><span /><ChartNoAxesCombined size={26} /></div>
          <strong>{t("frameOne")}</strong><p>{t("frameOneText")}</p>
        </div>
        <div className={styles.selectedFrame}>
          <span className={styles.frameNumber}>02</span>
          <AnimatePresence mode="wait" initial={false}>
            <motion.div key={changed ? "bike" : "car"} className={styles.vehicleArt} initial={{ opacity: 0, x: 8 }} animate={{ opacity: 1, x: 0 }} exit={{ opacity: 0, x: -8 }} transition={{ duration: reduced ? 0 : 0.18 }}>
              <span className={styles.artSun} />{changed ? <Bike size={83} strokeWidth={1.6} aria-hidden="true" /> : <CarFront size={83} strokeWidth={1.6} aria-hidden="true" />}
            </motion.div>
          </AnimatePresence>
          <strong>{changed ? t("bike") : t("car")}</strong><p>{t("frameTwoText")}</p>
          <i className={styles.handleTopLeft} /><i className={styles.handleTopRight} /><i className={styles.handleBottomLeft} /><i className={styles.handleBottomRight} />
        </div>
        <div className={`${styles.staticFrame} ${styles.lastFrame}`}>
          <span className={styles.frameNumber}>03</span><LockKeyhole size={11} className={styles.frameLock} aria-hidden="true" />
          <Leaf size={37} strokeWidth={1.5} aria-hidden="true" /><div><strong>{t("frameThree")}</strong><p>{t("frameThreeText")}</p></div>
        </div>
        <div className={styles.posterFooter}>MADE WITH INFOCRAFT <Sparkles size={9} /></div>
      </div>
      <Button type="button" variant="outline" aria-pressed={changed} onClick={() => setChanged(value => !value)} className={styles.instructionBubble}>
        <Sparkles size={15} /><span>{changed ? t("reset") : t("instruction")}</span>
      </Button>
      <div className={styles.previewCursor} aria-hidden="true"><MousePointer2 size={20} fill="currentColor" /><span>{t("you")}</span></div>
      <div className={styles.keptBadge} role="status"><Check size={14} />{changed ? t("changed") : t("kept")}</div>
    </div>
    <figcaption className={styles.previewCaption}>{t("caption")}</figcaption>
  </figure>;
}
