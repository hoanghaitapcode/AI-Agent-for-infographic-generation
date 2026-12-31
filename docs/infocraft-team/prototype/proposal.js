const $ = (id) => document.getElementById(id);
const paths = {
  menu: "M3 5h18M3 12h18M3 19h18",
  plus: "M12 3v18M3 12h18",
  down: "M5 9l7 7 7-7",
  arrow: "M3 12h17m-7-7 7 7-7 7",
  close: "M6 6l12 12M18 6 6 18",
  world:
    "M2 12a10 10 0 1 0 20 0 10 10 0 1 0-20 0M2 12h20M12 2c-6 4-6 16 0 20 6-4 6-16 0-20",
  tune: "M2 5h5m4 0h11M2 12h12m4 0h4M2 19h4m4 0h12M7 5a2 2 0 1 0 4 0 2 2 0 1 0-4 0M14 12a2 2 0 1 0 4 0 2 2 0 1 0-4 0M6 19a2 2 0 1 0 4 0 2 2 0 1 0-4 0",
  help: "M2 12a10 10 0 1 0 20 0 10 10 0 1 0-20 0M9 9a3 3 0 1 1 4 2.8q-1 .5-1 2M12 17h.01",
  text: "M4 7V4h16v3m-8-3v16m-4 0h8",
  upload: "M12 16V3m-5 5 5-5 5 5M3 16v5h18v-5",
  link: "M10 14l4-4M9 8l4-4a5 5 0 0 1 7 7l-4 4M15 16l-4 4a5 5 0 0 1-7-7l4-4",
};
function icon(name) {
  const size = ["menu", "help"].includes(name) ? 22 : 18;
  return (
    '<svg aria-hidden="true" width="' +
    size +
    '" height="' +
    size +
    '" viewBox="0 0 24 24" fill="none" stroke="currentColor" stroke-width="1.65" stroke-linecap="round" stroke-linejoin="round"><path d="' +
    paths[name] +
    '"/></svg>'
  );
}
document
  .querySelectorAll("[data-icon]")
  .forEach((el) => el.insertAdjacentHTML("afterbegin", icon(el.dataset.icon)));
const dialog = document.querySelector("dialog"),
  body = $("body");
function modal(title, html = "", type = "") {
  $("choices")?.hidePopover();
  dialog.className = type;
  $("title").textContent = title;
  dialog.setAttribute("aria-labelledby", "title");
  body.innerHTML = html;
  if (!dialog.open) dialog.showModal();
}
function action(text, fn, style = "primary", parent = body) {
  const b = document.createElement("button");
  b.textContent = text;
  b.className = style;
  b.onclick = fn;
  parent.append(b);
  return b;
}
$("close").onclick = () => dialog.close();
dialog.onclick = (e) => {
  if (e.target === dialog) {
    const r = dialog.getBoundingClientRect();
    if (
      e.clientX < r.left ||
      e.clientX > r.right ||
      e.clientY < r.top ||
      e.clientY > r.bottom
    )
      dialog.close();
  }
};
Object.assign(paths, {
  undo: "M9 5 3 11l6 6M4 11h10q7 0 7 8",
  redo: "m15 5 6 6-6 6M20 11H10q-7 0-7 8",
  full: "M3 9V3h6m6 0h6v6m0 6v6h-6m-6 0H3v-6",
  layout: "M3 4h18v16H3zM11 4v16m0-8h10",
});
for (const id of ["undo", "redo", "full"])
  $(id).firstElementChild.outerHTML = icon(id);
$("menu").innerHTML = icon("arrow");
$("menu").onclick = () => (location.href = "index.html");
$("help").onclick = () =>
  modal(
    "Xem đề xuất",
    "Chọn chữ trên bản xem trước để sửa trong phần Nội dung. Chọn bố cục và phong cách trong phần Thiết kế. Bản thử dùng minh họa quang hợp cố định và lưu nháp trong tab.",
  );
$("account").onclick = () =>
  modal("Tài khoản", "Phiên dùng thử trên thiết bị này.");
$("create").onclick = () => setGenerating(true);
const artifact = new URLSearchParams(location.search).get("draft") || "demo";
const raw = sessionStorage.getItem("flow.input." + artifact);
const input = JSON.parse(raw || "{}");
const sample = {
  title: "Quá trình quang hợp",
  intro:
    "Nhờ năng lượng ánh sáng, cây xanh tạo ra chất hữu cơ từ nước và khí carbon dioxide, đồng thời giải phóng oxygen.",
  items: [
    ["Hấp thụ ánh sáng", "Diệp lục trong lục lạp hấp thụ năng lượng ánh sáng."],
    [
      "Nhận nguyên liệu",
      "Rễ hút nước từ đất. Khí CO₂ đi vào lá qua khí khổng.",
    ],
    [
      "Pha sáng",
      "Tại màng thylakoid, năng lượng ánh sáng giúp tạo ATP và NADPH, đồng thời giải phóng O₂.",
    ],
    [
      "Pha tối",
      "Chu trình Calvin sử dụng ATP và NADPH để cố định CO₂, tạo tiền chất của đường.",
    ],
  ],
  formula: "6CO₂ + 6H₂O → C₆H₁₂O₆ + 6O₂",
};
const material = [input.text, ...(input.sources || []).map((s) => s.text)]
  .filter(Boolean)
  .join("\n");
const biology = !raw || /quang hợp/i.test(material);
const exact =
  input.keep || material.length > 240 || input.sources?.some((s) => s.text);
let initial = sample;
if (raw && (exact || !biology)) {
  const content = input.keep
    ? input.text
    : material || input.sources?.[0]?.name || "Infographic";
  const first = content.indexOf("\n");
  initial =
    first < 0
      ? { title: content, intro: "", items: [], formula: "" }
      : {
          title: content.slice(0, first),
          intro: content.slice(first + 1),
          items: [],
          formula: "",
        };
  if (!initial.title.trim()) {
    initial.title = content;
    initial.intro = "";
  }
  if (!exact) {
    if (/đại dương/i.test(content))
      initial = {
        title: "Các tầng sâu của đại dương",
        intro: "Càng xuống sâu, ánh sáng càng yếu và áp suất càng tăng.",
        items: [
          ["Tầng mặt", "Ánh sáng giúp tảo quang hợp."],
          ["Tầng chạng vạng", "Ánh sáng yếu dần theo độ sâu."],
          ["Tầng tối", "Nhiều sinh vật tự phát sáng."],
          ["Vực sâu", "Sinh vật thích nghi với áp suất rất lớn."],
        ],
        formula: "",
      };
    if (/chùa một cột/i.test(content))
      initial = {
        title: "Chùa Một Cột",
        intro: "Kiến trúc gợi hình ảnh một đóa sen vươn lên khỏi mặt nước.",
        items: [
          ["Mái", "Bốn góc mái cong hướng lên."],
          ["Khung gỗ", "Hệ dầm đỡ phần điện thờ."],
          ["Trụ đá", "Trụ đặt giữa hồ, nâng đỡ công trình."],
        ],
        formula: "",
      };
    if (/máy ảnh/i.test(content))
      initial = {
        title: "Cấu tạo máy ảnh",
        intro: "Ánh sáng đi qua ống kính để tạo ảnh trên cảm biến.",
        items: [
          ["Ống kính", "Hội tụ ánh sáng."],
          ["Khẩu độ", "Điều tiết lượng ánh sáng đi qua ống kính."],
          ["Màn trập", "Kiểm soát thời gian phơi sáng."],
          ["Cảm biến", "Chuyển ánh sáng thành tín hiệu điện."],
        ],
        formula: "",
      };
  }
}
if (raw && input.keep && initial.title.length > 95 && !initial.intro) {
  const split = initial.title.search(/[.!?]\s/);
  if (split > 0) {
    initial.intro = initial.title.slice(split + 1);
    initial.title = initial.title.slice(0, split + 1);
  }
}
const key = "flow.proposal." + artifact;
let saved = JSON.parse(sessionStorage.getItem(key) || "{}");
const defaults = {
  look: "aged-academia",
  layout: 0,
  color: 0,
  font: 0,
  ratio: 0,
  method: 0,
  variant: 0,
  quality: 1,
  res: 0,
  art: 0,
};
if (!biology) defaults.layout = 2;
if (!biology && /đại dương/i.test(material))
  Object.assign(defaults, { look: "storybook-watercolor", color: 1 });
if (input.styleName === "Đại dương")
  Object.assign(defaults, { look: "storybook-watercolor", color: 1 });
if (input.styleName === "Kiến trúc Việt Nam")
  Object.assign(defaults, { look: "technical-schematic", color: 2, font: 1 });
if (input.styleName === "Cấu tạo máy ảnh")
  Object.assign(defaults, { look: "technical-schematic", color: 1, font: 1 });
let state = saved.raw === raw ? saved.state : { data: initial, ...defaults };
let past = [],
  future = [],
  last = "",
  timer,
  zoom = 1;
function snapshot() {
  return JSON.stringify(state);
}
function store() {
  sessionStorage.setItem(key, JSON.stringify({ raw, state }));
  $("saved").textContent = "Đã lưu nháp";
  clearTimeout(timer);
  timer = setTimeout(() => ($("saved").textContent = ""), 1600);
}
function historyButtons() {
  $("undo").disabled = !past.length;
  $("redo").disabled = !future.length;
  $("create").disabled = !state.data.title.trim();
}
function remember(id) {
  if (!id || id !== last) past.push(snapshot());
  last = id;
  future = [];
}
function revert(from, to) {
  if (!from.length) return;
  to.push(snapshot());
  state = JSON.parse(from.pop());
  last = "";
  render();
  store();
}
$("undo").onclick = () => revert(past, future);
$("redo").onclick = () => revert(future, past);
function change(fn) {
  remember();
  fn();
  render();
  store();
}
function field(parent, name, obj, k, id) {
  const el = document.createElement("textarea");
  el.rows = 1;
  el.value = obj[k];
  el.id = "edit-" + id;
  el.placeholder = name;
  el.setAttribute("aria-label", name);
  el.oninput = () => {
    remember(id);
    obj[k] = el.value;
    previewPaper();
    store();
  };
  el.onfocus = () => highlight(id);
  el.onblur = () => {
    last = "";
    highlight(null);
  };
  parent.append(el);
}
function highlight(id) {
  document
    .querySelectorAll(".linked")
    .forEach((el) => el.classList.remove("linked"));
  if (id)
    [$("edit-" + id), $("view-" + id)].forEach((el) =>
      el?.classList.add("linked"),
    );
}
function go(id) {
  document.body.classList.remove("expanded");
  const el = $("edit-" + id);
  el.focus({ preventScroll: true });
  el.scrollIntoView({ block: "nearest" });
  highlight(id);
}
function render() {
  const d = state.data,
    doc = $("doc");
  doc.innerHTML = "<small>Tiêu đề</small>";
  field(doc, "Tiêu đề", d, "title", "title");
  doc.insertAdjacentHTML("beforeend", "<small>Mở đầu</small>");
  field(doc, "Mở đầu", d, "intro", "intro");
  d.items.forEach((item, i) => {
    const block = document.createElement("section");
    block.className = "block";
    block.innerHTML = "<b>0" + (i + 1) + "</b>";
    doc.append(block);
    field(block, "Tên mục " + (i + 1), item, 0, "h" + i);
    field(block, "Nội dung mục " + (i + 1), item, 1, "p" + i);
    const more = action(
      "•••",
      () => {
        modal("Mục " + (i + 1));
        function option(label, fn) {
          action(
            label,
            () => {
              dialog.close();
              change(fn);
            },
            "row",
          );
        }
        if (i)
          option("Chuyển lên", () =>
            d.items.splice(i - 1, 0, ...d.items.splice(i, 1)),
          );
        if (i < d.items.length - 1)
          option("Chuyển xuống", () =>
            d.items.splice(i + 1, 0, ...d.items.splice(i, 1)),
          );
        option("Xóa mục", () => d.items.splice(i, 1));
      },
      "more",
      block,
    );
    more.setAttribute("aria-label", "Sắp xếp hoặc xóa mục " + (i + 1));
  });
  action(
    "＋ Thêm mục",
    () => {
      change(() => d.items.push(["", ""]));
      go("h" + (d.items.length - 1));
    },
    "add",
    doc,
  );
  if (biology) {
    doc.insertAdjacentHTML(
      "beforeend",
      "<small>Phương trình tổng quát</small>",
    );
    field(doc, "Phương trình tổng quát", d, "formula", "formula");
  }
  previewPaper();
  controls();
}
const paper = $("paper"),
  stage = $("stage");
const themes = [
  ["#143f2a", "#fff9e9", "#b56621"],
  ["#163a61", "#f5faff", "#2165c2"],
  ["#552c22", "#fff1e6", "#a93d24"],
];
function previewPaper() {
  const d = state.data;
  const colors = themes[state.color];
  ["--ink", "--paper", "--spot"].forEach((k, i) =>
    paper.style.setProperty(k, colors[i]),
  );
  paper.className =
    (state.font ? "modern " : "") +
    ["radial", "columns", "tiles"][state.layout] +
    (state.variant ? " alternate" : "");
  paper.style.minHeight = [700, 840, 996][state.ratio] + "px";
  paper.dataset.art = state.art;
  paper.dataset.look = state.look;
  document.querySelector(".artifact").textContent = d.title;
  paper.innerHTML = biology
    ? '<div class="folio"><strong>SINH HỌC 12</strong><span>✳</span><strong>THỰC VẬT</strong></div>'
    : '<div class="folio"><span>✳</span></div>';
  paper.classList.toggle("plain", !biology);
  function copy(parent, id, text) {
    const el = action(text, () => go(id), "copy", parent);
    el.id = "view-" + id;
    el.onmouseenter = () => highlight(id);
    el.onmouseleave = () =>
      highlight(document.activeElement.id?.replace("edit-", ""));
  }
  copy(paper, "title", d.title);
  copy(paper, "intro", d.intro);
  const art = document.createElement("div");
  art.className = "art";
  paper.append(art);
  if (!biology) {
    const illustration = document.createElement("img");
    illustration.className = "reference";
    illustration.src = "assets/styles/" + state.look + ".svg";
    illustration.alt = "Minh họa mẫu theo phong cách đã chọn";
    art.append(illustration);
  }
  if (biology)
    art.innerHTML =
      '<div class="plant"><div class="sun"></div><img alt="Cây xanh và bộ rễ" src="assets/plant.png"></div>';
  d.items.forEach(([title, text], i) => {
    const box = document.createElement("div");
    box.className = "note";
    art.append(box);
    box.innerHTML = "<b>0" + (i + 1) + "</b>";
    copy(box, "h" + i, title);
    copy(box, "p" + i, text);
  });
  if (d.formula) {
    paper.insertAdjacentHTML(
      "beforeend",
      '<div class="caption"><span>PHƯƠNG TRÌNH TỔNG QUÁT</span></div>',
    );
    copy(paper, "formula", d.formula);
  }

  historyButtons();
  resize();
  if (document.activeElement.id.startsWith("edit-"))
    highlight(document.activeElement.id.slice(5));
}
function resize() {
  if (!stage.clientWidth) return;
  const scale =
    Math.min(
      (stage.clientWidth - 30) / 560,
      (stage.clientHeight - 20) / paper.offsetHeight,
    ) * zoom;
  paper.style.transform = "scale(" + scale + ")";
  $("frame").style.width = 560 * scale + "px";
  $("frame").style.height = paper.offsetHeight * scale + "px";
  $("fit").textContent = Math.round(scale * 100) + "%";
}
new ResizeObserver(resize).observe(stage);
new ResizeObserver(resize).observe(paper);
$("plus").onclick = () => {
  zoom = Math.min(3, zoom + 0.25);
  resize();
};
$("minus").onclick = () => {
  zoom = Math.max(0.5, zoom - 0.25);
  resize();
};
$("fit").onclick = () => {
  zoom = 1;
  resize();
};
$("full").onclick = () => document.body.classList.toggle("expanded");
document.addEventListener("keydown", (e) => {
  if (e.key === "Escape") document.body.classList.remove("expanded");
});
const catalog = {
  "craft-handmade": "Cắt giấy",
  "technical-schematic": "Bản vẽ kỹ thuật",
  "storybook-watercolor": "Màu nước",
  chalkboard: "Bảng phấn",
  "bold-graphic": "Pop art",
  claymation: "Đất sét 3D",
  "hand-drawn-edu": "Vẽ tay giáo dục",
  "aged-academia": "Học thuật cổ",
  origami: "Gấp giấy",
  "morandi-journal": "Nhật ký Morandi",
  kawaii: "Dễ thương",
  "lego-brick": "Khối lắp ghép",
  "ui-wireframe": "Khung giao diện",
  "pop-laboratory": "Phòng thí nghiệm",
  "subway-map": "Bản đồ tuyến",
  "ikea-manual": "Sổ hướng dẫn",
  knolling: "Sắp đặt vật thể",
  "corporate-memphis": "Doanh nghiệp",
  "cyberpunk-neon": "Neon",
  "pixel-art": "Điểm ảnh",
  "retro-pop-grid": "Retro hình học",
  "retro-popup-pop": "Retro cắt dán",
};
const layoutNames = ["Tỏa nhánh", "Tuần tự", "Lưới thẻ"];
const diagrams = [
  "M5 4h14v7H5zM39 4h14v7H39zM5 26h14v7H5zM39 26h14v7H39zM24 13h10v11H24zM19 11l5 4m10 0 5-4M19 26l5-4m10 0 5 4",
  "M6 3h17v31H6zM29 3h22v7H29zM29 15h22v7H29zM29 27h22v7H29z",
  "M5 3h22v14H5zM31 3h22v14H31zM5 21h22v13H5zM31 21h22v13H31z",
];
const options = {
  font: ["Kiểu chữ", "Có chân", "Không chân"],
  ratio: ["Khổ ảnh", "4:5 · Dọc", "2:3 · Dọc", "9:16 · Dọc"],
  method: ["Cách tạo", "Nền + chữ", "Sinh nguyên tấm"],
  art: ["Minh họa", "Màu tự nhiên", "Đơn sắc"],
  res: ["Độ phân giải", "1K", "2K", "4K"],
  quality: ["Chất lượng", "Thấp", "Vừa", "Cao"],
};
const featured = [
  "aged-academia",
  "storybook-watercolor",
  "technical-schematic",
];
function setDesign(values) {
  change(() => Object.assign(state, values));
}
function chooseLook(id) {
  const tech = [
    "technical-schematic",
    "ui-wireframe",
    "subway-map",
    "corporate-memphis",
  ].includes(id);
  setDesign({
    look: id,
    font: Number(tech),
    color: tech ? 1 : id === "aged-academia" ? 0 : 2,
    art: Number(tech),
  });
}
function tile(parent, name, visual, active, fn) {
  const b = action("", fn, "tile", parent);
  b.setAttribute("aria-pressed", active);
  b.setAttribute("aria-label", name);
  b.title = name;
  b.innerHTML = visual;
  if (parent.id !== "palettes") b.append(document.createTextNode(name));
}
function styleTile(parent, id) {
  tile(
    parent,
    catalog[id],
    '<img alt="" src="assets/styles/' + id + '.svg">',
    id === state.look,
    () => {
      if (dialog.open) dialog.close();
      chooseLook(id);
    },
  );
}
$("browse").onclick = () => {
  modal(
    "Phong cách",
    '<p>Ảnh tham khảo phong cách. Minh họa cây trong bản thử vẫn giữ nguyên.</p><div id="library" class="pick"></div>',
    "wide",
  );
  Object.keys(catalog).forEach((id) => styleTile($("library"), id));
};
function selectField(container, key, values = options[key]) {
  const label = document.createElement("label");
  label.textContent = values[0];
  const select = document.createElement("select");
  values.slice(1).forEach((v, i) => select.add(new Option(v, i)));
  select.value = state[key];
  select.onchange = () => setDesign({ [key]: +select.value });
  label.append(select);
  container.append(label);
}
function controls() {
  for (const id of [
    "layouts",
    "looks",
    "palettes",
    "settingsDesign",
    "output",
    "sub",
  ])
    $(id).replaceChildren();
  layoutNames.forEach((name, i) =>
    tile(
      $("layouts"),
      name,
      '<svg viewBox="0 0 58 37"><path d="' + diagrams[i] + '"/></svg>',
      i === state.layout,
      () => setDesign({ layout: i, variant: 0 }),
    ),
  );
  if (state.layout === 1)
    selectField($("sub"), "variant", [
      "Biến thể",
      "Các bước thực hiện",
      "Dòng thời gian",
    ]);
  (featured.includes(state.look)
    ? featured
    : [...featured.slice(0, 2), state.look]
  ).forEach((id) => styleTile($("looks"), id));
  $("reason").textContent =
    !biology && state.layout === 0
      ? "Các ý được sắp xếp quanh tiêu đề."
      : [
          "Đặt cây ở giữa để người đọc đối chiếu từng ý với minh họa.",
          "Xếp các ý theo thứ tự đọc từ trên xuống.",
          "Tách từng ý thành một thẻ để dễ đọc lướt.",
        ][state.layout];
  themes.forEach((colors, i) =>
    tile(
      $("palettes"),
      ["Rừng xanh", "Xanh biển", "Đất nung"][i],
      colors.map((c) => '<i style="background:' + c + '"></i>').join(""),
      state.color === i,
      () => setDesign({ color: i }),
    ),
  );
  ["art", "font", "ratio", "method"].forEach((k) =>
    selectField($("settingsDesign"), k),
  );
  ["res", "quality"].forEach((k) => selectField($("output"), k));
}
$("resetDesign").onclick = () => setDesign(defaults);
if (!biology) {
  $("hintline").textContent =
    "Minh họa mẫu theo phong cách đã chọn. Bản thử chưa sinh hình theo chủ đề.";
  document.querySelector(".project").textContent = "Dự án mẫu";
}
const defaultHint = $("hintline").textContent;
const defaultTitle = (document.title =
  state.data.title + " · Đề xuất · InfoCraft");
let phaseTimers = [],
  previousZoom,
  wasExpanded;
function setGenerating(active) {
  if (active === document.body.classList.contains("busy")) return;
  phaseTimers.forEach(clearTimeout);
  phaseTimers = [];
  if (active) {
    document.querySelector("dialog").close();
    previousZoom = zoom;
    wasExpanded = document.body.classList.contains("expanded");
    zoom = 1;
    highlight(null);
  }
  document.body.classList.toggle("expanded", !active && wasExpanded);
  document.body.classList.toggle("busy", active);
  for (const id of ["editor", "design", "frame", "menu"]) $(id).inert = active;
  $("create").hidden = active;
  $("cancelCreate").hidden = !active;
  $("generating").hidden = !active;
  $("hintline").textContent = active
    ? "Bạn có thể hủy tạo mà vẫn giữ nguyên bản thảo."
    : defaultHint;
  document.title = active ? "Đang tạo infographic · InfoCraft" : defaultTitle;
  const url = new URL(location.href);
  url.hash = active ? "generating" : "";
  history.replaceState(null, "", url);
  if (active) {
    try {
      store();
    } catch {
      setGenerating(false);
      modal(
        "Chưa lưu được đề xuất",
        "Bộ nhớ của tab đã đầy. Hãy thử lại với ít dữ liệu hơn.",
      );
      return;
    }
    const phases = [
      "Đang sắp xếp nội dung",
      "Đang dựng bố cục",
      "Đang tạo hình minh họa",
    ];
    $("phase").textContent = phases[0];
    phaseTimers = phases.slice(1).map((step, i) =>
      setTimeout(
        () => {
          $("phase").textContent = step;
        },
        (i + 1) * 1500,
      ),
    );
    phaseTimers.push(setTimeout(finishGeneration, 4800));
    stage.scrollTo(0, 0);
    $("cancelCreate").focus({ preventScroll: true });
  } else {
    zoom = previousZoom;
    $("create").focus({ preventScroll: true });
  }
  resize();
}
$("cancelCreate").onclick = () => setGenerating(false);
render();
if (sessionStorage.getItem("flow.workspace." + artifact)) {
  const view = action(
    "Xem kết quả",
    () => (location.href = "workspace.html?draft=" + artifact),
    "previousResult",
    document.querySelector("header"),
  );
  $("create").before(view);
}
$("mobilePreview").onclick = () => $("full").click();

window.addEventListener("pagehide", () => setGenerating(false));
if (location.hash === "#generating")
  history.replaceState(null, "", location.pathname + location.search);
