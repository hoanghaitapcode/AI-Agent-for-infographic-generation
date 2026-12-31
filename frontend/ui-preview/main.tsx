import { createRoot } from "react-dom/client";
import { useState } from "react";
import { Globe, Info } from "lucide-react";
import "../src/app/globals.css";
import {
  InfoCraftUI,
  Header,
  Button,
  ContentComposer,
  FileUploader,
  Modal,
  Drawer,
  Tooltip,
  IconButton,
  Input,
  Select,
  Disclosure,
  AIEditPanel,
  VersionPanel,
  Sidebar,
  ProposalLayout,
  StylePicker,
  LayoutPicker,
  Textarea,
  type ContentSource,
} from "@/components/infocraft";
import "./demo.css";
const styles = [
  ["bold-graphic", "Đồ họa"],
  ["origami", "Origami"],
  ["storybook-watercolor", "Màu nước"],
  ["chalkboard", "Bảng phấn"],
].map(([id, label]) => ({
  id,
  label,
  // Thumbnails are local SVG files served by both Vite and Next.
  // eslint-disable-next-line @next/next/no-img-element
  preview: <img src={"/styles/" + id + ".svg"} alt="" />,
}));
const layouts = [
  { id: "list", label: "Danh sách" },
  { id: "grid", label: "Lưới" },
];
const versions = [
  { id: "1", label: "Bản 1" },
  { id: "2", label: "Bản 2" },
];
function Demo() {
  const [value, setValue] = useState("");
  const [keep, setKeep] = useState(false);
  const [sources, setSources] = useState<ContentSource[]>([]);
  const [review, setReview] = useState<string>();
  const [message, setMessage] = useState("");
  const [title, setTitle] = useState("Sống xanh mỗi ngày");
  const [layout, setLayout] = useState("list");
  const [style, setStyle] = useState("bold-graphic");
  const [version, setVersion] = useState("2");
  const [prompt, setPrompt] = useState("");
  const [name, setName] = useState("");
  return (
    <InfoCraftUI>
      <Header brand="InfoCraft">
        <a href="#composer">Nhập liệu</a>
        <a href="#proposal">Đề xuất</a>
        <a href="#controls">Điều khiển</a>
        <Drawer
          title="Phiên bản"
          trigger={
            <Button compact variant="secondary">
              Lịch sử
            </Button>
          }
        >
          <VersionPanel
            options={versions}
            value={version}
            onValueChange={setVersion}
          />
        </Drawer>
      </Header>
      <main className="demo">
        <h1>
          Thư viện <em>React</em>
        </h1>
        <p>
          Thử các thành phần của InfoCraft với dữ liệu mẫu. Tệp chỉ hiển thị tên
          và không được tải lên.
        </p>
        <section id="composer">
          <h2>01　Nhập nội dung</h2>
          <ContentComposer
            value={value}
            onValueChange={setValue}
            keep={keep}
            onKeepChange={setKeep}
            sources={sources}
            onRemove={(id) => setSources(sources.filter((s) => s.id !== id))}
            onReview={setReview}
            attachments={
              <FileUploader
                onFiles={(files) =>
                  setSources([
                    ...sources,
                    ...files.map((f) => ({
                      name: f.name,
                      id: crypto.randomUUID(),
                      status: "ready" as const,
                    })),
                  ])
                }
              />
            }
            webAction={
              <Button
                compact
                variant="ghost"
                onClick={() =>
                  setSources([
                    ...sources,
                    {
                      name: "Nguồn web mẫu",
                      status: "ready",
                      id: crypto.randomUUID(),
                    },
                  ])
                }
              >
                <Globe size={16} />
                Tìm web
              </Button>
            }
            onSubmit={() => {
              setTitle(value.trim().split("\n")[0] || sources[0]?.name || "");
              document.getElementById("proposal")?.scrollIntoView();
            }}
          />
          <Modal
            title="Xác nhận đoạn mẫu"
            open={!!review}
            onOpenChange={(open) => {
              if (!open) setReview(undefined);
            }}
          >
            <p>
              Đoạn minh họa cho nguồn{" "}
              {sources.find((s) => s.id === review)?.name}. Demo không đọc dữ
              liệu thật.
            </p>
            <Button
              onClick={() => {
                setSources(
                  sources.map((s) =>
                    s.id === review ? { ...s, confirmed: true } : s,
                  ),
                );
                setReview(undefined);
              }}
            >
              Xác nhận
            </Button>
          </Modal>
        </section>
        <section id="proposal">
          <h2>02　Nội dung và thiết kế</h2>
          <ProposalLayout
            content={
              <Sidebar heading="Nội dung">
                <Textarea
                  id="draft"
                  label="Tiêu đề"
                  value={title}
                  onChange={(e) => setTitle(e.target.value)}
                />
                <Select label="Tỉ lệ" defaultValue="4:5">
                  <option>4:5</option>
                  <option>1:1</option>
                </Select>
              </Sidebar>
            }
            preview={
              <button
                type="button"
                className="sample"
                onClick={() => document.getElementById("draft")?.focus()}
              >
                <strong>{title}</strong>
                {styles.find((s) => s.id === style)?.preview}
                <span>
                  {layouts.find((l) => l.id === layout)?.label} · Bản {version}
                </span>
              </button>
            }
            design={
              <Sidebar heading="Thiết kế">
                <strong>Bố cục</strong>
                <LayoutPicker
                  value={layout}
                  onValueChange={setLayout}
                  options={layouts}
                />
                <strong>Phong cách</strong>
                <StylePicker
                  options={styles}
                  value={style}
                  onValueChange={setStyle}
                />
              </Sidebar>
            }
          />
        </section>
        <section id="controls">
          <h2>03　Điều khiển và chỉnh sửa</h2>
          <div className="examples">
            <div>
              <Input
                label="Tên dự án"
                value={name}
                onChange={(e) => setName(e.target.value)}
                error={name.length > 24 ? "Tên dài quá 24 ký tự" : undefined}
                hint="Tối đa 24 ký tự"
              />
              <div className="ic-row">
                <Modal
                  title="Thông tin dự án"
                  trigger={<Button>Chi tiết</Button>}
                >
                  <p>{name || "Chưa đặt tên"}</p>
                </Modal>
                <Button loading>Đang tạo</Button>
                <Tooltip text="Dữ liệu chỉ lưu trong phiên demo">
                  <IconButton label="Trợ giúp">
                    <Info size={18} />
                  </IconButton>
                </Tooltip>
              </div>
              <Disclosure summary="Cách dùng bàn phím">
                <p>
                  Trong ô nội dung, Enter xuống dòng. Ctrl hoặc ⌘ + Enter mở đề
                  xuất.
                </p>
              </Disclosure>
            </div>
            <div>
              <AIEditPanel
                value={prompt}
                onValueChange={setPrompt}
                onApply={(v) => setMessage("Đã nhận yêu cầu mẫu — " + v)}
              />
              <output>{message}</output>
            </div>
          </div>
        </section>
      </main>
    </InfoCraftUI>
  );
}
createRoot(document.getElementById("root")!).render(<Demo />);
