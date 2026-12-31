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
  $("choices").hidePopover();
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
const samples = [
  [
    "Quá trình quang hợp",
    189,
    270,
    "Giải thích quá trình quang hợp cho học sinh lớp 12. Minh họa cấu tạo lá, nguyên liệu, sản phẩm và so sánh pha sáng với pha tối.",
  ],
  [
    "Đại dương",
    475,
    259,
    "Mô tả các tầng sâu của đại dương, lượng ánh sáng và sinh vật đặc trưng ở từng tầng.",
  ],
  [
    "Kiến trúc Việt Nam",
    752,
    261,
    "Giới thiệu kiến trúc Chùa Một Cột bằng hình tách lớp, chú thích mái, hệ khung gỗ và trụ đá.",
  ],
  [
    "Cấu tạo máy ảnh",
    1030,
    267,
    "Trình bày cấu tạo máy ảnh và giải thích đường đi của ánh sáng từ ống kính đến cảm biến.",
  ],
];
function poster([name, x, w]) {
  // Only the four artwork rectangles are shown from the original V3 sheet.
  return (
    '<span class="image" role="img" aria-label="' +
    name +
    '" style="--size:' +
    (1487 / w) * 100 +
    "%;--pos:" +
    (x / (1487 - w)) * 100 +
    "% " +
    (649 / (1058 - (w * 335) / 268)) * 100 +
    '%"></span>'
  );
}
function grid(container) {
  samples.forEach((item) => {
    const b = action("", () => preview(item), "poster", container);
    b.innerHTML = poster(item);
    b.setAttribute("aria-label", item[0]);
  });
}
function preview(item) {
  modal(item[0], poster(item) + "<p>" + item[3] + "</p>");
  action("Dùng prompt mẫu", () => {
    $("prompt").value += ($("prompt").value ? "\n" : "") + item[3];
    dialog.close();
    mode(false);
    $("prompt").focus();
  });
  action(
    "Dùng phong cách này",
    () => {
      styleName = item[0];
      dialog.close();
      update();
    },
    "row",
  );
}
grid($("posters"));
let keep = false,
  web = false,
  styleName = "",
  options = {},
  sources = [];
const fields = ["prompt"];
const key = "infocraft.screen01.v3";
try {
  const draft = JSON.parse(sessionStorage.getItem(key) || "{}");
  fields.forEach((id) => ($(id).value = draft[id] || ""));
  keep = !!draft.keep;
  web = !!draft.web;
  sources = draft.sources || [];
  options = draft.options || {};
  styleName = draft.styleName || "";
  if (draft.brief) options.brief = draft.brief;
  if (draft.copy) {
    if (draft.prompt)
      sources.push({
        name: "Bản nháp cũ",
        text: keep ? draft.prompt : draft.copy,
      });
    if (keep || !draft.prompt) $("prompt").value = draft.copy;
  }
} catch {}
let timer;
function save() {
  try {
    sessionStorage.setItem(
      key,
      JSON.stringify({
        keep,
        web,
        sources,
        options,
        styleName,
        ...Object.fromEntries(fields.map((id) => [id, $(id).value])),
      }),
    );
    $("saved").textContent = "Đã lưu nháp";
    clearTimeout(timer);
    timer = setTimeout(() => ($("saved").textContent = ""), 1900);
  } catch {
    $("saved").textContent = "Chưa lưu nháp";
  }
}
let collapsed;
function toggleGallery(value) {
  collapsed = value;
  $("posters").hidden = value;
  $("all").innerHTML = value
    ? "Mở rộng" + icon("down")
    : "Xem tất cả" + icon("arrow");
}
$("all").onclick = () => {
  if (collapsed) return toggleGallery(false);
  modal("Khám phá infographic", '<div class="catalogue"></div>', "wide");
  grid(body.firstChild);
};
function update(persist = true) {
  $("web").setAttribute("aria-pressed", web);
  const text = $("prompt").value.trim();
  $("submit").disabled = keep
    ? !text || sources.some((s) => !s.confirmed)
    : !(text || sources.length);
  $("sources").hidden = !sources.length;
  $("sources").querySelector("summary").textContent =
    "Nguồn tài liệu (" + sources.length + ")";
  $("list").replaceChildren();
  sources.forEach((s, i) => {
    const row = document.createElement("div");
    row.className = "line";
    const name = document.createElement("span");
    name.textContent = s.name;
    row.append(name);
    if (keep) {
      if (s.confirmed) name.textContent += " · Đã thêm vào nội dung";
      else action("Chọn đoạn", () => sourceForm(false, s), "choose", row);
    }
    const remove = action(
      "",
      () => {
        sources.splice(i, 1);
        update();
      },
      "",
      row,
    );
    remove.innerHTML = icon("close");
    remove.setAttribute("aria-label", "Gỡ " + s.name);
    $("list").append(row);
  });
  const n =
    Object.keys(options).filter(
      (k) => k === "audience" || (keep ? k === "brief" : k !== "brief"),
    ).length + Number(!!styleName);
  $("count").textContent = n ? "(" + n + ")" : "";
  const shouldFold =
    sources.length > 0 || text.length > 320 || text.split("\n").length > 6;
  if (shouldFold !== update.fold) {
    toggleGallery(shouldFold);
    update.fold = shouldFold;
  }
  if (persist) save();
}
function mode(exact, persist = true) {
  keep = exact;
  $("exact").setAttribute("aria-checked", keep);
  $("web").hidden = keep;
  $("hint").hidden = !keep;
  $("prompt").placeholder = keep
    ? "Nhập hoặc dán nội dung cần giữ nguyên…"
    : "Mô tả ý tưởng hoặc nhập nội dung infographic của bạn…";
  $("submit").firstElementChild.textContent = "Xem đề xuất";
  update(persist);
}
mode(keep, false);
$("exact").onclick = () => mode(!keep);
fields.forEach((id) => ($(id).oninput = () => update()));
$("web").onclick = () => {
  web = !web;
  update();
};
$("add").onclick = () => {
  const r = $("add").getBoundingClientRect();
  Object.assign($("choices").style, {
    left: Math.min(r.left, innerWidth - 220) + "px",
    top: (innerHeight - r.bottom < 160 ? r.top - 146 : r.bottom + 4) + "px",
  });
};
function sourceForm(link = false, exact = false) {
  modal(
    exact ? "Chọn đoạn nội dung" : link ? "Thêm URL" : "Dán văn bản",
    link
      ? '<input id="data" aria-label="URL" type="url" placeholder="https://" required><small>Prototype chỉ lưu đường dẫn, không tải nội dung.</small>'
      : '<textarea id="data" aria-label="Nội dung nguồn" rows="7" placeholder="Dán văn bản tại đây..."></textarea>',
  );
  const data = $("data");
  if (exact) {
    data.value = exact.text || "";
    if (!exact.text)
      data.placeholder =
        "Bản thử nghiệm chưa trích xuất tài liệu. Dán đoạn cần giữ vào đây…";
    body.insertAdjacentHTML(
      "beforeend",
      "<small>Kiểm tra và chỉnh đoạn văn bản muốn giữ trước khi xác nhận.</small>",
    );
  }
  action(exact ? "Xác nhận" : "Thêm nguồn", () => {
    if (!data.value.trim() || (link && !data.reportValidity()))
      return data.focus();
    if (exact) {
      $("prompt").value += ($("prompt").value ? "\n" : "") + data.value;
      exact.confirmed = true;
    } else
      sources.push({
        name: link
          ? data.value
          : "Văn bản · " + data.value.trim().split(/\s+/).length + " từ",
        text: link ? "" : data.value,
      });
    dialog.close();
    update();
  });
  data.focus();
}
$("paste").onclick = () => sourceForm();
$("url").onclick = () => sourceForm(true);

$("upload").onclick = () => {
  $("choices").hidePopover();
  $("files").click();
};
function addFiles(files) {
  for (const f of files)
    sources.push({
      name: f.name + " · " + Math.ceil(f.size / 1024) + " KB (mô phỏng)",
    });
  update();
}
$("files").onchange = (e) => {
  addFiles(e.target.files);
  e.target.value = "";
};
$("suggest").ondragover = (e) => e.preventDefault();
$("suggest").ondrop = (e) => {
  if (e.dataTransfer.files.length) {
    e.preventDefault();
    addFiles(e.dataTransfer.files);
  }
};
$("settings").onclick = () => {
  modal("Tùy chọn nâng cao", "", "drawer");
  const prefs = [["audience", "Đối tượng người xem"]];
  if (keep) prefs.push(["brief", "Yêu cầu thiết kế (tùy chọn)"]);
  else
    prefs.push(
      ["lang", "Ngôn ngữ đầu ra", ["Tiếng Việt", "Tiếng Anh"]],
      ["tone", "Giọng văn", ["Tự nhiên", "Học thuật", "Thân thiện"]],
      ["length", "Độ chi tiết", ["Vừa phải", "Ngắn gọn", "Chi tiết"]],
      ["must", "Thông tin bắt buộc giữ"],
      ["omit", "Thông tin cần loại trừ"],
      ["outside", "Bổ sung kiến thức ngoài nguồn", true],
      ["cite", "Trích dẫn nguồn", true],
    );
  const selected = { ...options };
  if (styleName)
    action(
      "Bỏ phong cách · " + styleName,
      () => {
        styleName = "";
        update();
        $("settings").click();
      },
      "row",
    );
  for (const [id, label, choices] of prefs) {
    const l = document.createElement("label");
    l.textContent = label + " ";
    body.append(l);
    const el = document.createElement(
      id === "brief" ? "textarea" : Array.isArray(choices) ? "select" : "input",
    );
    if (choices === true) {
      el.type = "checkbox";
      el.checked = !!options[id];
    } else if (choices) {
      choices.forEach((x) => el.add(new Option(x, x)));
      el.value = options[id] || choices[0];
    } else el.value = options[id] || "";
    if (id === "brief") el.rows = 4;
    el.oninput = () => {
      const v = choices === true ? el.checked : el.value;
      if (!v || v === choices?.[0]) delete selected[id];
      else selected[id] = v;
    };
    l.append(el);
  }
  action("Áp dụng", () => {
    options = selected;
    dialog.close();
    update();
  });
};
$("menu").onclick = () => {
  modal("Sinh học 12", "<small>Dự án đang mở</small>", "drawer");
  action("Quá trình quang hợp", () => dialog.close(), "row");
};
$("account").onclick = () =>
  modal("Tài khoản", "Phiên dùng thử trên thiết bị này.");
$("help").onclick = () =>
  modal(
    "Trợ giúp",
    "<p>Nhập ý tưởng hoặc thêm nguồn. Chọn “Giữ nguyên nội dung” nếu đã có bản hoàn chỉnh.</p><p>Enter để xuống dòng. ⌘ hoặc Ctrl + Enter để tiếp tục.</p><small>Prototype cục bộ. Bản nháp lưu trong phiên của tab. Không tải tài liệu lên máy chủ, đọc URL hay gọi AI.</small>",
  );
document.addEventListener("keydown", (e) => {
  if ((e.metaKey || e.ctrlKey) && e.key === "Enter" && !dialog.open) {
    e.preventDefault();
    $("submit").click();
  }
});

$("submit").onclick = () => {
  save();
  const draft = JSON.stringify({
    text: $("prompt").value,
    keep,
    sources,
    styleName,
    web,
    options,
  });
  let id = sessionStorage.getItem("flow.id");
  if (!id || sessionStorage.getItem("flow.input." + id) !== draft)
    id = crypto.randomUUID();
  sessionStorage.setItem("flow.id", id);
  sessionStorage.setItem("flow.input." + id, draft);
  location.href = "proposal.html?draft=" + id;
};
