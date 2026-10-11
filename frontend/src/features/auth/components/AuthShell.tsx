import Link from "next/link";
import { ArrowLeft, ArrowUpRight, Check, Layers3, Sparkles } from "lucide-react";
import type { ReactNode } from "react";
import styles from "../auth.module.css";

export function AuthShell({ children }: { children: ReactNode }) {
  return (
    <div className={`dark ${styles.shell}`}>
      <header className={styles.header}>
        <Link href="/" className={styles.brand} aria-label="InfoCraft VI — Trang chủ">
          <span><Layers3 size={22} /></span>InfoCraft <small>VI</small>
        </Link>
        <Link href="/" className={styles.back}><ArrowLeft size={16} /> Về trang chủ</Link>
      </header>
      <main className={styles.main}>
        <aside className={styles.story} aria-label="Không gian sáng tạo InfoCraft">
          <span className={styles.eyebrow}><Sparkles size={15} /> MỘT GÓC NHÌN MỚI</span>
          <h2>Ý tưởng của bạn.<br />Dấu ấn của bạn.</h2>
          <p>Một không gian để biến nội dung tiếng Việt thành những câu chuyện bằng hình ảnh.</p>
          <div className={styles.poster} aria-label="Thiết kế minh họa: Khám phá, kết nối, sáng tạo">
            <span className={styles.posterLabel}>INFOCRAFT / CẢM HỨNG MỖI NGÀY</span>
            <h3>Điều hay bắt đầu<br />từ một ý tưởng.</h3>
            <div className={styles.posterSteps}>{["Khám phá", "Kết nối", "Sáng tạo"].map((text, i) => <div key={text}><span>0{i + 1}</span><strong>{text}</strong><ArrowUpRight size={17} /></div>)}</div>
            <div className={styles.posterFooter}>KỂ CÂU CHUYỆN THEO CÁCH CỦA BẠN <Sparkles size={17} /></div>
          </div>
          <div className={styles.storyNotes}><span><Check size={15} /> Nội dung tiếng Việt</span><span><Check size={15} /> Thiết kế có cấu trúc</span></div>
        </aside>
        <section className={styles.formColumn}>{children}</section>
      </main>
      <footer className={styles.footer}>InfoCraft VI · Kể chuyện bằng hình ảnh.</footer>
    </div>
  );
}
