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
Object.assign(paths, {
  region: "M8 3H4v4m7-4h2m3 0h4v4m0 4v2M4 11v2m0 4v4h4m3 0h2m2-6 7 3-3 1-1 3z",
  photo: "M3 3h18v18H3zM3 18l6-6 4 4 3-3 5 5M15 7a2 2 0 1 0 .1 0",
  back: "M20 12H4m7-7-7 7 7 7",
  undo: "M9 5 3 11l6 6M4 11h10q7 0 7 8",
  redo: "m15 5 6 6-6 6M20 11H10q-7 0-7 8",
  full: "M3 9V3h6m6 0h6v6m0 6v6h-6m-6 0H3v-6",
  fit: "M9 3v6H3m12-6v6h6m0 6h-6v6M3 15h6v6",
  pointer: "M4 3l16 9-7 1 4 7-3 1-4-7-5 5z",
  type: "M4 8V4h16v4M12 4v16m-4 0h8",
  shape: "M3 3h12v12H3zM15 9a6 6 0 1 1-6 6",
  layers: "M2 7l10-5 10 5-10 5zM2 12l10 5 10-5M2 17l10 5 10-5",
  hand: "M7 13V6a1.5 1.5 0 0 1 3 0v5-8a1.5 1.5 0 0 1 3 0v8-6a1.5 1.5 0 0 1 3 0v7-4a1.5 1.5 0 0 1 3 0v8q0 6-6 6-4 0-6-3l-4-6q-1-4 4 0z",
  download: "M12 3v12m-5-5 5 5 5-5M3 15v5h18v-5",
  spark: "M10 3Q10 12 2 12q8 0 8 9 0-9 8-9-8 0-8-9M19 2v6m-3-3h6",
});
document.querySelectorAll("[data-icon]").forEach((b) => {
  b.insertAdjacentHTML("afterbegin", icon(b.dataset.icon));
  if (!b.textContent) b.setAttribute("aria-label", b.title);
});
const palettes = [
  ["#fff9e9", "#143f2a", "#b56621"],
  ["#f5faff", "#163a61", "#2165c2"],
  ["#fff1e6", "#552c22", "#a93d24"],
];
const plant = new Image();
plant.src = "assets/plant.png";
const canvas = $("art"),
  ctx = canvas.getContext("2d"),
  viewport = $("viewport"),
  input = $("inline");
const fonts = ["Georgia", "Viet", "Book"];
function base() {
  const list = [];
  function txt(
    text,
    x,
    y,
    w,
    size,
    font = 1,
    bold = false,
    align = "left",
    tone = 1,
  ) {
    list.push({ type: "text", text, x, y, w, size, font, bold, align, tone });
  }
  txt("S I N H   H Ọ C   1 2", 48, 39, 320, 15, 1, true);
  txt("T H Ự C   V Ậ T", 430, 39, 320, 15, 1, true, "right");
  txt(sample.title, 22, 99, 756, 60, 0, true, "center");
  txt(sample.intro, 68, 197, 664, 21, 1, false, "center");
  list.push({ type: "plant", x: 229, y: 361, w: 342 });
  sample.items.forEach(([name, body], i) => {
    const x = i % 2 ? 580 : 48,
      y = i < 2 ? 318 : 586;
    txt("0" + (i + 1), x, y, 136, 35, 2, false, "left", 2);
    txt(name, x, y + 54, 178, 26, 0, true);
    txt(body, x, y + (i < 2 ? 127 : 96), 177, 19);
  });
  txt("PHƯƠNG TRÌNH TỔNG QUÁT", 60, 872, 680, 16, 1, true, "center", 2);
  txt(sample.formula, 35, 916, 730, 34, 1, true, "center");
  return { list, palette: 0 };
}
let flat = new URLSearchParams(location.search).get("mode") === "flat";
const labelMode = flat ? "Sinh nguyên tấm" : "Nền + chữ";
$("kind").textContent = labelMode;
document.title = labelMode + " · Quá trình quang hợp · InfoCraft";
const params = new URLSearchParams(location.search),
  artifact = params.get("draft");
const key = artifact
  ? "flow.workspace." + artifact
  : flat
    ? "infocraft.workspace.flat.v1"
    : "infocraft.workspace.v2";
const returnUrl = artifact
  ? "proposal.html?draft=" + artifact
  : "proposal.html";
let pageH = 1000;
function syncSheet() {
  const v = current(),
    s = v.sheet;
  if (!s) return;
  flat = !!s.method;
  document.querySelector(".project").textContent = s.sun
    ? "Sinh học 12"
    : "Dự án mẫu";
  pageH = s.height;
  if (canvas.height !== 2 * pageH) canvas.height = 2 * pageH;
  $("kind").textContent = flat ? "Sinh nguyên tấm" : "Nền + chữ";
  document.querySelector(".artifact").textContent = s.title;
  canvas.setAttribute("aria-label", s.title);
  document.title = $("kind").textContent + " · " + s.title + " · InfoCraft";
}
let region = null;
const photos = new Map(),
  rasters = new WeakMap();

let doc = JSON.parse(sessionStorage.getItem(key) || "null") || {
  versions: [flat ? { list: [], palette: 0 } : base()],
  index: 0,
};
if (artifact && !sessionStorage.getItem(key)) location.replace("index.html");
const targetIndex = doc.versions.findIndex(
  (v) => v.id === params.get("result"),
);
if (targetIndex >= 0) doc.index = targetIndex;
const current = () => doc.versions[doc.index],
  items = () => current().list,
  selected = () => items()[sel];
let sel = -1,
  tool = "pointer",
  zoom = 1,
  scale = 1,
  drag = null,
  previous = [],
  future = [],
  startEdit,
  mode = "page";
function face(a) {
  return (
    (a.font === 2 ? "italic " : a.bold ? "600 " : "") +
    a.size +
    "px " +
    fonts[a.font]
  );
}
function lines(a) {
  ctx.font = face(a);
  const rows = [];
  for (const p of a.text.split("\n")) {
    let line = "";
    for (const word of p.split(" ")) {
      if (line && ctx.measureText(line + " " + word).width > a.w) {
        rows.push(line);
        line = "";
      }
      line += (line ? " " : "") + word;
      while (ctx.measureText(line).width > a.w && line.length > 1) {
        let n = line.length - 1;
        while (n > 1 && ctx.measureText(line.slice(0, n)).width > a.w) n--;
        rows.push(line.slice(0, n));
        line = line.slice(n);
      }
    }
    rows.push(line);
  }
  return rows;
}
const height = (a) =>
  a.type === "text"
    ? lines(a).length * a.size * 1.29
    : a.type === "plant"
      ? (a.w * 4) / 3
      : a.type === "photo"
        ? a.w * a.ratio
        : a.h || a.w;
function drawBase() {
  const [bg, ink, spot] = palettes[current().palette];
  ctx.setTransform(2, 0, 0, 2, 0, 0);
  ctx.fillStyle = bg;
  ctx.fillRect(0, 0, 800, pageH);
  ctx.strokeStyle = ink + "88";
  ctx.lineWidth = 1;
  const sheet = current().sheet;
  if (!sheet?.modern) ctx.strokeRect(18, 18, 764, pageH - 36);
  if (sheet) {
    for (const box of sheet.boxes) {
      if (sheet.layout === 2) ctx.strokeRect(box.x, box.y, box.w, box.h);
      else ctx.fillRect(box.x, box.y, 2, box.h);
    }
  }
  for (const y of sheet
    ? [sheet.top.y + sheet.top.h, sheet.bottom].filter(Boolean)
    : [76, 849]) {
    ctx.beginPath();
    ctx.moveTo(47, y);
    ctx.lineTo(753, y);
    ctx.stroke();
  }
  function sun(x, y, r) {
    ctx.save();
    ctx.translate(x, y);
    ctx.fillStyle = "#f5ba44";
    ctx.strokeStyle = "#dea13b";
    ctx.beginPath();
    ctx.arc(0, 0, r * 0.48, 0, 7);
    ctx.fill();
    for (let i = 0; i < 60; i++) {
      ctx.rotate(Math.PI / 30);
      ctx.beginPath();
      ctx.moveTo(0, r * 0.56);
      ctx.lineTo(0, r * (i % 2 ? 0.83 : 1));
      ctx.stroke();
    }
    ctx.restore();
  }
  sun(400, 49, 16);
  if (!sheet) sun(478, 337, 71);
  else if (sheet.sun) {
    const r = sheet.sun;
    sun(r.x + r.w / 2, r.y + r.h / 2, r.w / 2);
  }
}
function drawLayers(layers) {
  for (const a of layers) {
    ctx.fillStyle = a.color || palettes[current().palette][a.tone || 1];
    if (a.type === "patch") {
      if (a.effect === "gray") {
        const pixels = ctx.getImageData(a.x * 2, a.y * 2, a.w * 2, a.h * 2),
          data = pixels.data;
        for (let j = 0; j < data.length; j += 4)
          data[j] =
            data[j + 1] =
            data[j + 2] =
              Math.round(
                data[j] * 0.3 + data[j + 1] * 0.59 + data[j + 2] * 0.11,
              );
        ctx.putImageData(pixels, a.x * 2, a.y * 2);
      } else {
        ctx.fillStyle =
          a.effect === "erase" ? palettes[current().palette][0] : "#ffca3659";
        ctx.fillRect(a.x, a.y, a.w, a.h);
      }
    } else if (a.type === "photo") {
      const img = photos.get(a.src);
      if (img) ctx.drawImage(img, a.x, a.y, a.w, height(a));
    } else if (a.type === "plant") {
      ctx.save();
      ctx.globalCompositeOperation = "multiply";
      if (a.mono) ctx.filter = "grayscale(1)";
      if (a.soft) ctx.globalAlpha = 0.84;
      ctx.drawImage(plant, a.x, a.y, a.w, height(a));
      ctx.restore();
    } else if (a.type === "text") {
      const rows = lines(a);
      ctx.textBaseline = "middle";
      ctx.textAlign = a.align;
      rows.forEach((s, i) =>
        ctx.fillText(
          s,
          a.x +
            (a.align === "center" ? a.w / 2 : a.align === "right" ? a.w : 0),
          a.y + (i + 0.5) * a.size * 1.29,
        ),
      );
    } else if (a.type === "circle") {
      ctx.beginPath();
      ctx.arc(a.x + a.w / 2, a.y + a.w / 2, a.w / 2, 0, 7);
      ctx.fill();
    } else ctx.fillRect(a.x, a.y, a.w, a.w);
  }
}
function paint() {
  syncSheet();
  const v = current();
  ctx.setTransform(2, 0, 0, 2, 0, 0);
  if (flat) {
    if (rasters.get(v)?.color !== v.palette) {
      drawBase();
      drawLayers(v.source || base().list);
      const bg = document.createElement("canvas");
      bg.width = 1600;
      bg.height = canvas.height;
      bg.getContext("2d").drawImage(canvas, 0, 0);
      rasters.set(v, { image: bg, color: v.palette });
    }
    ctx.drawImage(rasters.get(v).image, 0, 0, 800, pageH);
  } else drawBase();
  if (v.light || v.contrast) {
    const layer = ctx.getImageData(0, 0, 1600, canvas.height),
      d = layer.data;
    const lut = Uint8ClampedArray.from(
      { length: 256 },
      (_, i) =>
        (i - 128) * (1 + (v.contrast || 0) / 100) + 128 + (v.light || 0),
    );
    for (let j = 0; j < d.length; j += 4) {
      d[j] = lut[d[j]];
      d[j + 1] = lut[d[j + 1]];
      d[j + 2] = lut[d[j + 2]];
    }
    ctx.putImageData(layer, 0, 0);
  }
  drawLayers(items());
  mark();
  const thumb = $("versions").querySelector("[aria-pressed=true] canvas");
  if (thumb) thumb.getContext("2d").drawImage(canvas, 0, 0, 160, thumb.height);
}
function mark() {
  const a = region || selected();
  $("box").classList.toggle("region", !!region);
  $("box").hidden =
    !a || !input.hidden || document.body.classList.contains("view");
  if (!a) return;
  const style = {
    left: a.x * scale + "px",
    top: a.y * scale + "px",
    width: a.w * scale + "px",
    height: height(a) * scale + "px",
  };
  Object.assign($("box").style, style);
  if (!input.hidden)
    Object.assign(input.style, style, {
      font: face(a).replace(a.size + "px", a.size * scale + "px"),
      lineHeight: "1.29",
      textAlign: a.align,
      color: a.color || palettes[current().palette][a.tone],
    });
}
function fit() {
  syncSheet();
  const pad = innerWidth <= 760 ? 26 : 46;
  scale = Math.max(
    0.05,
    Math.min(
      (viewport.clientWidth - pad) / 800,
      (viewport.clientHeight - pad) / pageH,
    ) * zoom,
  );
  $("sheet").style.width = 800 * scale + "px";
  $("sheet").style.height = pageH * scale + "px";
  $("percent").textContent = Math.round(scale * 100) + "%";
  mark();
}
function thumbs() {
  $("versions").replaceChildren();
  const id = doc.index;
  doc.versions.forEach((v, i) => {
    const b = document.createElement("button");
    b.innerHTML = '<canvas width="160" height="200"></canvas>V' + (i + 1);
    b.setAttribute("aria-pressed", i === id);
    b.onclick = () => {
      doc.index = i;
      sel = -1;
      render();
      save();
    };
    doc.index = i;
    paint();
    b.firstChild.height = Math.round(pageH / 5);
    b.firstChild
      .getContext("2d")
      .drawImage(canvas, 0, 0, 160, b.firstChild.height);
    $("versions").append(b);
  });
  doc.index = id;
  paint();
  $("versions")
    .querySelector("[aria-pressed=true]")
    .scrollIntoView({ block: "nearest", inline: "nearest" });
}
const snapshot = () => JSON.stringify(doc);
function save() {
  if (artifact) {
    const url = new URL(location.href);
    if (!current().id) current().id = crypto.randomUUID();
    url.searchParams.set("result", current().id);
    history.replaceState(null, "", url);
  }
  try {
    sessionStorage.setItem(key, snapshot());
    $("saved").textContent = "Đã lưu trong tab";
  } catch {
    $("saved").textContent = "Chưa lưu được bản nháp";
  }
  $("undo").disabled = !previous.length;
  $("redo").disabled = !future.length;
}
function record(before) {
  if (before !== snapshot()) {
    previous.push(before);
    if (previous.length > 60) previous.shift();
    future = [];
    save();
  }
}
function edit(fn) {
  const before = snapshot();
  fn();
  record(before);
  render();
}
function revert(from, to) {
  if (!from.length) return;
  to.push(snapshot());
  doc = JSON.parse(from.pop());
  sel = -1;
  save();
  render();
}
$("undo").onclick = () => revert(previous, future);
$("redo").onclick = () => revert(future, previous);
function duplicate(next = false) {
  edit(() => {
    const v = structuredClone(current());
    if (next) v.palette = (v.palette + 1) % 3;
    v.id = crypto.randomUUID();
    doc.index = doc.versions.push(v) - 1;
    sel = -1;
  });
}
$("duplicate").onclick = () => duplicate();
function button(parent, text, fn, cls = "wideButton") {
  const b = document.createElement("button");
  b.className = cls;
  b.textContent = text;
  b.onclick = fn;
  parent.append(b);
  return b;
}
function modal(title, copy) {
  $("title").textContent = title;
  $("body").replaceChildren();
  const p = document.createElement("p");
  p.textContent = copy;
  $("body").append(p);
  document.querySelector("dialog").showModal();
  return $("body");
}
const closeModal = () => document.querySelector("dialog").close();
$("close").onclick = closeModal;
function panel() {
  const p = $("panel"),
    a = selected();
  p.innerHTML = '<div class="line"><h2></h2></div>';
  const title = p.querySelector("h2");
  if (a || mode !== "page")
    button(p.firstChild, "Đóng", () => select(-1), "").id = "clear";
  if (mode === "layers") {
    title.textContent = "Các lớp";
    items().forEach((v, i) =>
      button(p, v.text || names[v.type], () => select(i), "row"),
    );
    button(p, flat ? "Ảnh gốc · Khóa" : "Nền trang", background, "row");
    return;
  }
  if (mode === "region") {
    title.textContent = region ? "Vùng đã chọn" : "Khoanh vùng";
    if (region) assistantPanel(p);
    else
      p.insertAdjacentHTML(
        "beforeend",
        "<p>Kéo trên ảnh để chọn phần muốn chỉnh sửa.</p>",
      );
    return;
  }
  if (mode === "background") {
    title.textContent = flat ? "Ảnh gốc · Khóa" : "Nền trang";
    if (flat)
      p.insertAdjacentHTML(
        "beforeend",
        "<p>Chữ gốc nằm trong ảnh. Khoanh vùng để thử thay chữ hoặc thêm một lớp mới.</p>",
      );
    button(p, "Khoanh vùng", () => $("region").click(), "wideButton accent");
    for (const [k, label] of [
      ["light", "Độ sáng"],
      ["contrast", "Độ tương phản"],
    ]) {
      const l = document.createElement("label"),
        r = document.createElement("input");
      r.type = "range";
      r.min = -50;
      r.max = 50;
      r.value = current()[k] || 0;
      l.textContent = label;
      r.setAttribute("aria-label", label);
      p.append(l, r);
      let initial = snapshot();
      r.onfocus = () => (initial = snapshot());
      r.oninput = () => {
        current()[k] = +r.value;
        paint();
      };
      r.onchange = () => {
        record(initial);
        initial = snapshot();
      };
    }
    assistantPanel(p);
    return;
  }
  if (!a) {
    title.textContent = "Chỉnh sửa bằng AI";
    title.insertAdjacentHTML("afterbegin", icon("spark"));
    assistantPanel(p);
    p.insertAdjacentHTML(
      "beforeend",
      '<label>Bảng màu</label><div class="swatches"></div>',
    );
    palettes.forEach((colors, i) => {
      const b = button(
        p.lastChild,
        "",
        () => edit(() => (current().palette = i)),
        "swatch",
      );
      b.title = ["Rừng xanh", "Biển sâu", "Đất nung"][i];
      b.setAttribute("aria-label", b.title);
      b.setAttribute("aria-pressed", i === current().palette);
      b.innerHTML = colors
        .map((c) => '<i style="background:' + c + '"></i>')
        .join("");
    });
    button(
      p,
      "Tạo lại",
      () => {
        const m = modal(
          "Tạo phiên bản mới",
          "Bản thử sẽ giữ nguyên nội dung và bố cục, sau đó áp dụng bảng màu kế tiếp. Phiên bản hiện tại vẫn được giữ lại.",
        );
        button(
          m,
          "Tạo phiên bản mới",
          () => {
            closeModal();
            duplicate(true);
          },
          "primary",
        );
      },
      "wideButton accent",
    ).insertAdjacentHTML("afterbegin", icon("spark"));
    button(p, "Quay lại đề xuất", () => (location.href = returnUrl));
    return;
  }
  title.textContent = names[a.type];
  if (a.type === "patch") {
    button(p, "Xóa hiệu ứng", () =>
      edit(() => {
        items().splice(sel, 1);
        sel = -1;
      }),
    );
    return;
  }
  function field(label, el, key, number = false) {
    const l = document.createElement("label");
    l.textContent = label;
    l.htmlFor = el.id = "prop-" + key;
    p.append(l, el);
    el.value = a[key] ?? palettes[current().palette][a.tone || 1];
    let before = snapshot();
    el.onfocus = () => {
      before = snapshot();
    };
    el.oninput = () => {
      a[key] = number ? +el.value : el.value;
      paint();
      if (el.type === "range") l.textContent = label + " · " + el.value;
    };
    el.onchange = () => {
      record(before);
      before = snapshot();
    };
  }
  if (a.type === "text") {
    const t = document.createElement("textarea");
    t.rows = 2;
    field("Nội dung", t, "text");
    const f = document.createElement("select");
    ["Georgia", "Be Vietnam Pro", "Newsreader Italic"].forEach((n, i) =>
      f.add(new Option(n, i)),
    );
    field("Kiểu chữ", f, "font", true);
  }
  const range = document.createElement("input");
  range.type = "range";
  range.min = 10;
  range.max = a.type === "text" ? 100 : 650;
  field(
    a.type === "text" ? "Cỡ chữ" : "Kích thước",
    range,
    a.type === "text" ? "size" : "w",
    true,
  );
  if (!["plant", "photo"].includes(a.type)) {
    const c = document.createElement("input");
    c.type = "color";
    field("Màu", c, "color");
  }
  assistantPanel(p);
  button(p, "Xóa thành phần", () =>
    edit(() => {
      items().splice(sel, 1);
      sel = -1;
    }),
  );
}
const names = {
  photo: "Ảnh bổ sung",
  patch: "Hiệu ứng vùng",
  text: "Văn bản",
  plant: "Minh họa",
  circle: "Hình tròn",
  square: "Hình vuông",
};
function render() {
  region = null;
  mode = "page";
  setTool("pointer");
  thumbs();
  panel();
  fit();
}
function select(i) {
  region = null;
  sel = i;
  mode = "page";
  setTool("pointer");
  panel();
  mark();
}
function setTool(t) {
  tool = t;
  $("guide").hidden = t !== "region";
  for (const id of ["pointer", "hand", "region"])
    $(id).classList.toggle("active", id === t);
  canvas.style.cursor = t === "hand" ? "grab" : "default";
}
function startTyping() {
  const a = selected();
  if (a?.type !== "text") return;
  startEdit = snapshot();
  input.value = a.text;
  input.hidden = false;
  mark();
  input.focus();
  input.select();
}
input.oninput = () => {
  selected().text = input.value;
  paint();
};
input.onblur = () => {
  input.hidden = true;
  record(startEdit);
  mark();
  panel();
};
input.onkeydown = (e) => {
  if (e.key === "Escape" || (e.key === "Enter" && (e.ctrlKey || e.metaKey))) {
    e.preventDefault();
    input.blur();
  }
};
$("pointer").onclick = () => select(-1);
$("hand").onclick = () => {
  select(-1);
  setTool("hand");
};
$("layers").onclick = () => {
  select(-1);
  mode = "layers";
  panel();
};
function add(a) {
  edit(() => {
    sel = items().push(a) - 1;
    mode = "page";
    setTool("pointer");
  });
}
$("text").onclick = () => {
  add({
    type: "text",
    text: "Nhập văn bản",
    x: 225,
    y: 450,
    w: 350,
    size: 28,
    tone: 1,
    align: "center",
    font: 1,
  });
  startTyping();
};
$("shape").onclick = () => {
  const m = modal("Thêm hình", "Chọn hình rồi kéo đến vị trí mong muốn.");
  for (const type of ["circle", "square"])
    button(m, names[type], () => {
      closeModal();
      add({ type, x: 345, y: 440, w: 100, color: "#f2bc53" });
    });
};
function hit(e) {
  const r = canvas.getBoundingClientRect(),
    x = (e.clientX - r.left) / scale,
    y = (e.clientY - r.top) / scale;
  return items().findLastIndex(
    (a) => x >= a.x && x <= a.x + a.w && y >= a.y && y <= a.y + height(a),
  );
}
canvas.onpointerdown = (e) => {
  if (e.button !== 0) return;
  const pan = tool === "hand" || document.body.classList.contains("view");
  if (!pan && tool === "region") {
    canvas.setPointerCapture(e.pointerId);
    drag = { area: true, ...point(e) };
    region = null;
    mark();
    return;
  }
  if (!pan) {
    const i = hit(e);
    if (i < 0) {
      background();
      return;
    }
    select(i);
    if (selected()?.type === "patch") return;
  }
  if (!pan && !selected()) return;
  canvas.setPointerCapture(e.pointerId);
  drag = {
    pan,
    x: e.clientX,
    y: e.clientY,
    left: pan ? viewport.scrollLeft : selected().x,
    top: pan ? viewport.scrollTop : selected().y,
    before: snapshot(),
  };
};
canvas.onpointermove = (e) => {
  if (drag?.area) {
    const { x, y } = point(e);
    region = {
      x: Math.min(x, drag.x),
      y: Math.min(y, drag.y),
      w: Math.abs(x - drag.x),
      h: Math.abs(y - drag.y),
    };
    mark();
    return;
  }
  if (!drag && tool === "region") {
    canvas.style.cursor = "crosshair";
    return;
  }
  if (!drag) {
    canvas.style.cursor =
      tool === "hand" || document.body.classList.contains("view")
        ? "grab"
        : hit(e) >= 0
          ? "move"
          : "default";
    return;
  }
  const dx = e.clientX - drag.x,
    dy = e.clientY - drag.y;
  if (drag.pan) {
    viewport.scrollTo(drag.left - dx, drag.top - dy);
    return;
  }
  const a = selected();
  if (!a) return;
  a.x = Math.max(0, Math.min(800 - a.w, drag.left + dx / scale));
  a.y = Math.max(0, Math.min(pageH - height(a), drag.top + dy / scale));
  paint();
};
canvas.onlostpointercapture = () => {
  if (drag?.area) {
    if (!region || region.w < 6 || region.h < 6) region = null;
    mark();
    panel();
    if (region) $("guide").hidden = true;
  } else if (drag) record(drag.before);
  drag = null;
};
canvas.ondblclick = () => {
  if (!document.body.classList.contains("view")) startTyping();
};
viewport.onclick = (e) => {
  if (e.target === viewport) select(-1);
};
$("less").onclick = () => {
  zoom = Math.max(0.5, zoom - 0.25);
  fit();
};
$("more").onclick = () => {
  zoom = Math.min(4, zoom + 0.25);
  fit();
};
$("fit").onclick = $("percent").onclick = () => {
  zoom = 1;
  fit();
};
$("show").onclick = $("exit").onclick = () => {
  document.body.classList.toggle("view");
  zoom = 1;
  fit();
};
$("menu").onclick = () => (location.href = returnUrl);
$("download").onclick = () => {
  const m = modal(
    "Tải xuống",
    "Phiên bản " + (doc.index + 1) + " · PNG · 1600 × " + canvas.height + " px",
  );
  button(
    m,
    "Tải ảnh PNG",
    () =>
      canvas.toBlob((blob) => {
        const a = document.createElement("a");
        a.href = URL.createObjectURL(blob);
        a.download =
          "InfoCraft-" +
          (flat ? "flat" : "layers") +
          "-V" +
          (doc.index + 1) +
          ".png";
        a.click();
        setTimeout(() => URL.revokeObjectURL(a.href), 60000);
        closeModal();
      }),
    "primary",
  );
};
document.addEventListener("keydown", (e) => {
  if (
    document.querySelector("dialog").open ||
    e.target.matches("input,textarea,select")
  )
    return;
  if (e.key === "Escape") {
    if (document.body.classList.contains("view")) $("exit").click();
    else select(-1);
  }
  if ((e.metaKey || e.ctrlKey) && e.key.toLowerCase() === "z") {
    e.preventDefault();
    $(e.shiftKey ? "redo" : "undo").click();
  }
});
new ResizeObserver(fit).observe(viewport);
Promise.all([
  ...doc.versions.flatMap((v) =>
    [...v.list, ...(v.source || [])]
      .filter((a) => a.type === "photo")
      .map((a) => loadPhoto(a.src)),
  ),
  plant.decode(),
  document.fonts.load("italic 35px Book"),
  document.fonts.load("600 20px Viet"),
  document.fonts.load("20px Viet"),
]).then(() => {
  for (const v of doc.versions)
    for (const a of v.source || v.list) {
      if (!a.fitHeight) continue;
      while (a.size > 5 && height(a) > a.fitHeight + 1) a.size -= 0.5;
      a.y += Math.max(0, (a.fitHeight - height(a)) / 2);
      delete a.fitHeight;
    }
  render();
  setTool("pointer");
  save();
});
window.addEventListener("pageshow", (e) => {
  if (e.persisted) location.reload();
});

function point(e) {
  const r = canvas.getBoundingClientRect();
  return {
    x: Math.round(Math.max(0, Math.min(800, (e.clientX - r.left) / scale))),
    y: Math.round(Math.max(0, Math.min(pageH, (e.clientY - r.top) / scale))),
  };
}
function background() {
  select(-1);
  mode = "background";
  panel();
}
$("region").onclick = () => {
  select(-1);
  mode = "region";
  setTool("region");
  $("guide").textContent = "Kéo để chọn vùng · Esc để thoát";
  panel();
};
function assistantPanel(p) {
  const a = selected(),
    local = mode === "region";
  if (mode !== "page" || a)
    p.insertAdjacentHTML("beforeend", "<h3>Chỉnh sửa bằng AI</h3>");
  const form = document.createElement("form");
  form.className = "ask";
  form.innerHTML =
    '<textarea rows="2" aria-label="Yêu cầu chỉnh sửa"></textarea><div class="line"><span>Mô phỏng · Tạo bản mới</span><button aria-label="Áp dụng yêu cầu" title="Áp dụng yêu cầu">' +
    icon("arrow") +
    "</button></div>";
  p.append(form);
  const field = form.querySelector("textarea");
  field.placeholder = local
    ? "Bạn muốn sửa gì trong vùng này?"
    : a
      ? "Bạn muốn sửa gì ở lớp này?"
      : "Bạn muốn thay đổi gì?";
  const suggestions = document.createElement("div");
  suggestions.className = "samples";
  p.append(suggestions);
  const hint = document.createElement("p");
  hint.className = "hint";
  hint.setAttribute("role", "status");
  p.append(hint);
  const choices = local
    ? ["Tô sáng", "Đen trắng", "Xóa vùng", "Thay chữ"]
    : a
      ? a.type === "text"
        ? ["Phóng to", "Thu nhỏ", "Thay chữ", "Đổi màu"]
        : ["Phóng to", "Thu nhỏ"]
      : ["Xanh biển", "Đất nung", "Tăng sáng"];
  for (const label of choices)
    button(
      suggestions,
      label,
      () => {
        field.value = label === "Thay chữ" ? "Thay chữ thành: " : label;
        field.focus();
      },
      "example",
    );
  if (!a && !local && mode === "page") {
    hint.textContent = flat
      ? "Ảnh gốc đã khóa. Khoanh vùng để sửa hoặc thêm lớp mới."
      : "Nhấp đúp để sửa chữ. Kéo để di chuyển từng lớp.";
    button(
      p,
      "Khoanh vùng chỉnh sửa",
      () => $("region").click(),
      "areaBtn",
    ).insertAdjacentHTML("afterbegin", icon("region"));
  }
  field.onkeydown = (e) => {
    if (e.key === "Enter" && !e.shiftKey && !e.isComposing) {
      e.preventDefault();
      form.requestSubmit();
    }
  };
  form.onsubmit = (e) => {
    e.preventDefault();
    const q = field.value.trim(),
      v = structuredClone(current()),
      target = v.list[sel];
    const replacement = q.match(
      /^(?:thay|sửa|đổi)\s+(?:chữ|văn bản)(?:\s+thành)?\s*:\s*(.+)$/is,
    )?.[1];
    function unsupported() {
      hint.textContent =
        "Bản thử chỉ hỗ trợ các gợi ý phía trên. Chọn một gợi ý rồi bấm ↑.";
    }
    if (local) {
      const effect = /tô sáng|đánh dấu/i.test(q)
        ? "highlight"
        : /đen trắng/i.test(q)
          ? "gray"
          : /xóa vùng/i.test(q) || replacement
            ? "erase"
            : null;
      if (!effect || !region) return unsupported();
      v.list.push({ ...region, type: "patch", effect });
      if (replacement) {
        const { x, y, w, h } = region,
          t = {
            type: "text",
            text: replacement,
            x,
            y,
            w,
            size: Math.min(60, Math.floor(h / 1.3)),
            tone: 1,
            align: "center",
            font: 0,
            bold: true,
          };
        while (t.size > 8 && height(t) > h) t.size--;
        if (t.size < 8 || height(t) > h) {
          hint.textContent = "Vùng quá nhỏ. Kéo chọn một vùng lớn hơn.";
          return;
        }
        t.y += (h - height(t)) / 2;
        v.list.push(t);
      }
    } else if (target) {
      if (replacement && target.type === "text") target.text = replacement;
      else if (/đổi màu/i.test(q) && target.type === "text")
        target.color = palettes[(v.palette + 1) % 3][2];
      else if (/phóng to|thu nhỏ/i.test(q)) {
        const prop = target.type === "text" ? "size" : "w";
        target[prop] = Math.min(
          prop === "size" ? 100 : 650,
          Math.max(
            10,
            Math.round(target[prop] * (/phóng to/i.test(q) ? 1.12 : 0.88)),
          ),
        );
      } else return unsupported();
    } else if (/xanh biển|xanh dương/i.test(q)) v.palette = 1;
    else if (/đất nung/i.test(q)) v.palette = 2;
    else if (/rừng xanh/i.test(q)) v.palette = 0;
    else if (/tăng sáng|sáng hơn/i.test(q))
      v.light = Math.min(50, (v.light || 0) + 14);
    else return unsupported();
    if (JSON.stringify(v) === JSON.stringify(current())) {
      hint.textContent = "Phiên bản này đã có thiết lập đó.";
      return;
    }
    edit(() => {
      v.id = crypto.randomUUID();
      doc.index = doc.versions.push(v) - 1;
      sel = -1;
    });
    $("saved").textContent = "Đã tạo V" + (doc.index + 1);
  };
  if (local)
    hint.textContent = "Xóa vùng sẽ phủ màu nền. Thay chữ sẽ thêm lớp chữ mới.";
}
async function loadPhoto(src) {
  const img = new Image();
  img.src = src;
  await img.decode();
  photos.set(src, img);
  return img;
}
$("photo").onclick = () => $("upload").click();
$("upload").onchange = async (e) => {
  const file = e.target.files[0];
  if (!file) return;
  e.target.value = "";
  try {
    const bitmap = await createImageBitmap(file),
      c = document.createElement("canvas");
    const factor = Math.min(1, 600 / Math.max(bitmap.width, bitmap.height));
    c.width = Math.max(1, Math.round(bitmap.width * factor));
    c.height = Math.max(1, Math.round(bitmap.height * factor));
    c.getContext("2d").drawImage(bitmap, 0, 0, c.width, c.height);
    bitmap.close();
    const src = c.toDataURL("image/png");
    await loadPhoto(src);
    const ratio = c.height / c.width,
      w = Math.min(210, 320 / ratio);
    add({
      type: "photo",
      src,
      ratio,
      w,
      x: 400 - w / 2,
      y: 500 - (w * ratio) / 2,
    });
  } catch {
    modal("Không đọc được ảnh", "Thử lại với ảnh PNG, JPEG hoặc WebP.");
  }
};
