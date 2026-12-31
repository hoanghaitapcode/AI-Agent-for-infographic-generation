const main = document.querySelector("#content");
const escapeHTML = (s) =>
  s.replaceAll("&", "&amp;").replaceAll("<", "&lt;").replaceAll(">", "&gt;");
let timer;
async function copy(value) {
  try {
    await navigator.clipboard.writeText(value);
  } catch {
    prompt("Sao chép thủ công", value);
    return;
  }
  const toast = document.querySelector("#toast");
  toast.textContent = "Đã sao chép";
  clearTimeout(timer);
  timer = setTimeout(() => (toast.textContent = ""), 1600);
}
const heading = (group, name, intro) =>
  '<div class="eyebrow">' +
  group +
  " / 1.0 RC1</div><h1>" +
  name +
  '</h1><p class="lead">' +
  intro +
  "</p>";
const code = (s, label = "HTML") =>
  '<div class="copybar">' +
  label +
  "<button data-copy>Sao chép mã</button></div><pre>" +
  escapeHTML(s) +
  "</pre>";
const demo = (title, body, desc = "") =>
  "<h2>" +
  title +
  "</h2><p>" +
  desc +
  '</p><div class="demo"><div class="preview">' +
  body +
  "</div>" +
  code(body) +
  "</div>";
const link = (url, title, desc) =>
  '<a class="link" href="' +
  url +
  '"><h3>' +
  title +
  " ↗</h3><small>" +
  desc +
  "</small></a>";
const grid = (filter) =>
  '<div class="tokens">' +
  Object.entries(tokens)
    .filter(([k, v]) => filter(k, v))
    .map(
      ([k, v]) =>
        '<button class="token" data-token="' +
        k +
        '">' +
        (v.startsWith("#")
          ? '<span style="background:' + v + '"></span>'
          : "") +
        "<code>" +
        k +
        "</code><small>" +
        v +
        "</small></button>",
    )
    .join("") +
  "</div>";
const example = `<link rel="stylesheet" href="design-system/components.css">
<section class="ic">
  <button type="button" class="ic-button">Tạo infographic</button>
</section>`;
const checks = [
  "Chọn đúng cấu trúc màn hình. Hành động chính dễ nhận biết và không cạnh tranh với nút phụ.",
  "Dùng token có sẵn cho màu, kích thước và khoảng cách. Ghi lý do nếu cần thêm token.",
  "Thử chữ tiếng Việt có dấu, tiêu đề dài, nhiều nguồn và trạng thái rỗng.",
  "Kiểm tra chuột, Tab, Shift + Tab, Enter, Space và Esc. Focus rõ và trở về nút mở sau khi đóng hộp thoại.",
  "Có nhãn cho trường nhập và nút chỉ có icon. Trạng thái vẫn rõ khi bỏ màu.",
  "Đo tương phản trên nền thật. Mục tiêu tối thiểu 4.5:1 cho chữ thường và 3:1 cho chữ lớn.",
  "Thử ở 390, 768, 1024 và 1440 px. Kiểm tra điểm chuyển bố cục và phóng to 200%.",
  "Kiểm tra đang xử lý, hủy, lỗi, thử lại và quay về. Không tự xóa bản thảo.",
  "Nêu phần còn mô phỏng và đính kèm ảnh trước / sau trong pull request.",
];
const pages = {
  start: () =>
    heading(
      "BẮT ĐẦU",
      "InfoCraft <em>Design System</em>",
      "Bộ quy chuẩn cho các trang mới của InfoCraft, trích từ ba màn hình đã duyệt. Đây là bản ứng viên để team rà soát trước khi tích hợp.",
    ) +
    '<div class="hero">' +
    ["aged-academia", "storybook-watercolor", "technical-schematic"]
      .map((n) => '<img src="styles/' + n + '.svg" alt="">')
      .join("") +
    "</div>" +
    '<h2>Bắt đầu một trang mới</h2><p>Giữ nguyên thư mục design-system. Import components.css một lần và bọc khu vực sử dụng bằng lớp ic. Đổi đường dẫn theo vị trí trang. Thử trực tiếp ở các mục Thành phần.</p><div class="demo">' +
    code(example) +
    "</div>" +
    '<div class="links">' +
    link("#patterns", "Bố cục", "Chọn mẫu theo tác vụ") +
    link("#colors", "Token", "Sao chép biến CSS") +
    link("#actions", "Component", "Thử trạng thái và lấy mã") +
    "</div>" +
    "<h2>Nguyên tắc thị giác</h2><p>Để tác phẩm mang màu sắc chính. Dùng nền sáng, chữ gọn và xanh cobalt cho thao tác quan trọng. Chỉ mở thuộc tính khi người dùng cần. Giữ Newsreader nghiêng cho từ nhấn trong tiêu đề lớn.</p>" +
    "<h2>Phạm vi áp dụng</h2><p>Prototype lưu giao diện tham chiếu gốc. Thư viện CSS là bản tách riêng cho trang mới. Bộ khoảng cách, trạng thái lỗi và các biến thể nút là đề xuất chuẩn hóa. Logo, font và màu nhận diện vẫn chờ duyệt chính thức.</p>",
  patterns: () =>
    heading(
      "BẮT ĐẦU",
      "Ba màn hình",
      "Mở mẫu ở từng trạng thái để kiểm tra bố cục. Muốn kiểm tra dữ liệu xuyên suốt, bắt đầu ở màn 01 và giữ nguyên tab.",
    ) +
    '<div class="links">' +
    link("../prototype/", "01 · Nhập nội dung", "Composer và Gallery") +
    link(
      "../prototype/proposal.html",
      "02 · Đề xuất",
      "Nội dung, xem trước và thiết kế",
    ) +
    link(
      "../prototype/workspace.html",
      "03 · Nền + chữ",
      "Chỉnh trực tiếp từng lớp",
    ) +
    link(
      "../prototype/workspace.html?mode=flat",
      "03 · Nguyên tấm",
      "Ảnh khóa và lớp phủ",
    ) +
    "</div>" +
    "<h2>01 · Một điểm bắt đầu</h2><p>Header cao 56 px. Composer chiếm 60% chiều rộng, tối đa 900 px. Gallery rộng 80%, tối đa 1200 px. Từ 680 px trở xuống dùng hai cột ảnh. Từ 540 px trở xuống, công tắc xuống hàng. Có nguồn, hơn 320 ký tự hoặc hơn 6 dòng thì thu Gallery.</p>" +
    '<h2>02 · Duyệt trước khi tạo</h2><p>Từ 1024 px, dùng ba vùng theo tỷ lệ mục tiêu 26 / 52 / 22. Cột trái giới hạn 304–420 px, cột phải 284–360 px. Chọn chữ ở giữa để đưa con trỏ về bên trái. Từ 761 đến 1023 px, hiển thị nội dung và thiết kế cạnh nhau. Từ 760 px trở xuống, xếp dọc. Hai trường hợp hẹp đều có nút Xem trước.</p><div class="demo">' +
    code(
      ".proposal { display: grid; grid-template-columns: var(--ic-proposal); }",
      "CSS · desktop",
    ) +
    "</div>" +
    "<p>Trong lúc tạo, giữ nguyên bản thảo, khóa các thao tác sửa và cho phép hủy. Chỉ chuyển Workspace khi tạo xong.</p>" +
    "<h2>03 · Một Workspace</h2><p>Canvas ở giữa, thanh công cụ 59 px bên trái, bảng thuộc tính 282–342 px bên phải. Từ 760 px trở xuống, chuyển bảng xuống dưới. Khả năng chỉnh sửa phụ thuộc từng lớp. Chế độ Sinh nguyên tấm khóa ảnh gốc, vẫn cho thêm chữ mới.</p>",
  colors: () =>
    heading(
      "NỀN TẢNG",
      "Màu sắc",
      "Bấm mẫu để sao chép var(--ic-…). Màu của tác phẩm được quản lý riêng với màu giao diện.",
    ) +
    grid((k, v) => v.startsWith("#")) +
    "<h2>Cách dùng</h2><p>Primary cho CTA và lựa chọn hiện tại. Editorial dành cho chữ serif nhấn. Dùng page cho màn nhập, stage cho preview, canvas cho Editor. Muted chỉ dùng cho thông tin phụ trên nền đủ tương phản. Kèm thông báo chữ khi báo lỗi.</p>",
  type: () =>
    heading(
      "NỀN TẢNG",
      "Con chữ <em>tiếng Việt</em>",
      "Be Vietnam Pro 400 và 600 cho giao diện. Newsreader Italic tạo điểm nhấn ngắn. Hai font được đóng gói cục bộ.",
    ) +
    [
      ["display", "Bạn muốn tạo <em>infographic</em> gì?"],
      ["section", "Khám phá infographic"],
      ["dialog-title", "Thêm nguồn"],
      ["panel", "Nội dung"],
      ["input", "Mô tả ý tưởng của bạn…"],
      ["body", "Lá cây hấp thụ ánh sáng để quang hợp."],
      ["label", "Giữ nguyên nội dung"],
      ["caption", "Đã lưu trong tab"],
    ]
      .map(
        ([id, t], i) =>
          '<div class="typeRow"><code>--ic-' +
          id +
          " · " +
          tokens["--ic-" + id] +
          '</code><div style="font-size:var(--ic-' +
          id +
          ");font-weight:" +
          (i < 4 ? 600 : 400) +
          ";letter-spacing:" +
          (i < 2 ? "-1px" : "normal") +
          '">' +
          t +
          "</div></div>",
      )
      .join("") +
    "<p>Kiểm tra dấu ở chữ ă, ắ, ấ, ể, ỗ, ự. Hạn chế ép chiều cao dòng cho tiêu đề nhiều dòng.</p>",
  space: () =>
    heading(
      "NỀN TẢNG",
      "Kích thước & hiệu ứng",
      "Dùng nhịp 4 px cho trang mới. Các kích thước đặc thù của prototype được giữ nguyên. Bấm một ô để lấy biến CSS.",
    ) +
    grid(
      (k, v) =>
        (!v.startsWith("#") &&
          !/font|serif|semibold|regular|caption|label|body|input$|panel|dialog-title|section|display|leading/.test(
            k,
          )) ||
        k === "--ic-header-input",
    ) +
    "<p>Ưu tiên đường viền nhẹ. Dùng bóng cho bề mặt nổi và giấy xem trước. Tôn trọng tùy chọn giảm chuyển động.</p>",
  icons: () =>
    heading(
      "NỀN TẢNG",
      "Biểu tượng",
      "Bấm để sao chép SVG inline. Khung 24 × 24, nét 1.65, đầu nét tròn. Hiển thị ở 18 px trong nút và 21–22 px trên toolbar. Đặt aria-label cho nút chỉ có icon.",
    ) +
    '<div class="symbols">' +
    Object.entries(symbols)
      .map(
        ([k, svg]) =>
          '<button class="symbol" data-symbol="' +
          k +
          '">' +
          svg.replace(
            "<svg ",
            '<svg width="22" height="22" aria-hidden="true" ',
          ) +
          k +
          "</button>",
      )
      .join("") +
    "</div>",
  actions: () =>
    heading(
      "THÀNH PHẦN",
      "Nút thao tác",
      "Một hành động chính cho mỗi tác vụ. Dùng nút phụ để quay lại hoặc hủy. Di chuột và nhấn Tab để xem trạng thái.",
    ) +
    demo(
      "Mức ưu tiên",
      `<button type="button" class="ic-button">Tạo infographic</button>
<button type="button" class="ic-button ic-secondary">Hủy tạo</button>
<button type="button" class="ic-button ic-ghost">Quay lại</button>`,
      "Các nút mẫu chỉ trình bày kiểu hiển thị. Gắn hành động trong trang sử dụng.",
    ) +
    demo(
      "Trạng thái",
      `<button class="ic-button" disabled>Xem đề xuất</button>
<button class="ic-button" aria-busy="true" disabled>Đang lưu</button>
<button class="ic-button ic-compact ic-ghost" aria-pressed="true">Đã chọn</button>`,
    ),
  fields: () =>
    heading(
      "THÀNH PHẦN",
      "Nhập liệu & công tắc",
      "Nhãn cần hiển thị cả khi trường đã có giá trị. Lỗi phải chỉ rõ cách sửa.",
    ) +
    demo(
      "Trường nhập và lựa chọn",
      `<label class="ic-field">Tên dự án
  <input class="ic-input" value="Sinh học 12">
</label>
<label class="ic-field">Cách tạo
  <select class="ic-input"><option>Nền + chữ</option><option>Sinh nguyên tấm</option></select>
</label>`,
    ) +
    demo(
      "Thông báo lỗi",
      `<label class="ic-field">Địa chỉ nguồn
  <input type="url" class="ic-input" aria-invalid="true" aria-describedby="url-error" value="example">
  <span class="ic-error" id="url-error">Nhập đường dẫn đầy đủ, gồm https://</span>
</label>`,
    ) +
    demo(
      "Công tắc",
      `<label class="ic-switch">Giữ nguyên nội dung
  <input type="checkbox" role="switch">
</label>`,
      "Bấm nhãn hoặc nhấn Space. Trên màn 01, mặc định tắt. Bật công tắc vẫn giữ nội dung đã nhập.",
    ),
  composition: () =>
    heading(
      "THÀNH PHẦN",
      "Composer & thẻ chọn",
      "Mẫu rút gọn cho trang mới. Tham khảo prototype để lấy đầy đủ luồng nguồn và các điều kiện xác nhận.",
    ) +
    demo(
      "Composer",
      `<div class="ic-composer">
  <textarea aria-label="Nội dung" placeholder="Mô tả ý tưởng hoặc nhập nội dung…"></textarea>
  <div class="ic-row">
    <label class="ic-switch">Giữ nguyên nội dung<input type="checkbox" role="switch"></label>
    <button class="ic-button" disabled>Xem đề xuất</button>
  </div>
</div>`,
      "Thử nhập chữ để bật CTA. Bản demo không gửi nội dung.",
    ) +
    demo(
      "Chọn phong cách",
      '<div class="ic-row" role="group" aria-label="Phong cách">' +
        ["aged-academia", "storybook-watercolor", "technical-schematic"]
          .map(
            (name, i) =>
              '\n<button class="ic-choice" aria-pressed="' +
              (i === 0) +
              '"><img alt="" src="styles/' +
              name +
              '.svg">' +
              ["Học thuật cổ", "Màu nước", "Bản vẽ kỹ thuật"][i] +
              "</button>",
          )
          .join("") +
        "\n</div>",
      "Giữ một lựa chọn duy nhất. Ảnh ở đây dùng đường dẫn tương đối từ design-system/.",
    ),
  overlays: () =>
    heading(
      "THÀNH PHẦN",
      "Hộp thoại & ngăn bên",
      "Dùng hộp thoại cho tác vụ ngắn. Dùng ngăn bên cho nhiều tùy chọn liên quan. Thử nhấn Esc để đóng.",
    ) +
    [false, true]
      .map((drawer) => {
        const name = drawer ? "Tùy chọn nâng cao" : "Thêm nguồn",
          id = drawer ? "preferences" : "source";
        return demo(
          name,
          `<button class="ic-button ic-secondary" onclick="document.getElementById('${id}').showModal()">${name}</button>
<dialog class="ic-dialog${drawer ? " ic-drawer" : ""}" id="${id}" aria-labelledby="${id}-title">
  <form method="dialog">
    <h2 id="${id}-title">${name}</h2>
    <p>Đây là nội dung mẫu.</p>
    <button class="ic-button">Đóng</button>
  </form>
</dialog>`,
        );
      })
      .join("") +
    demo(
      "Mở rộng tại chỗ",
      '<details class="ic-disclosure"><summary>Thông số ảnh</summary><p>Độ phân giải và chất lượng.</p></details>',
    ),
  review: () =>
    heading(
      "BÀN GIAO",
      "Checklist review",
      "Đánh dấu trong phiên này trước khi gửi pull request. Các mục kiểm tra là tiêu chí đề xuất cho trang mới.",
    ) +
    '<h2 id="count"></h2>' +
    checks
      .map(
        (c, i) =>
          '<label class="check"><input type="checkbox" ' +
          (sessionStorage.getItem("ic.check." + i) ? "checked" : "") +
          ">" +
          c +
          "</label>",
      )
      .join("") +
    '<button id="reset" class="ic-button ic-secondary">Bỏ đánh dấu</button>',
};
function updateCount() {
  const boxes = main.querySelectorAll(".check input");
  if (!boxes.length) return;
  document.querySelector("#count").textContent =
    main.querySelectorAll(":checked").length + " / " + checks.length + " mục";
  boxes.forEach((el, i) =>
    el.checked
      ? sessionStorage.setItem("ic.check." + i, "1")
      : sessionStorage.removeItem("ic.check." + i),
  );
}
function render() {
  const id = location.hash.slice(1),
    page = Object.hasOwn(pages, id) ? id : "start";
  main.innerHTML = pages[page]();
  document.querySelectorAll("nav a").forEach((a) => {
    if (a.hash === "#" + page) a.setAttribute("aria-current", "page");
    else a.removeAttribute("aria-current");
  });
  document.title = main.querySelector("h1").textContent + " · InfoCraft";
  window.scrollTo(0, 0);
  main.focus({ preventScroll: true });
  updateCount();
  const composer = main.querySelector(".ic-composer");
  if (composer) {
    const input = composer.querySelector("textarea"),
      cta = composer.querySelector("button");
    input.oninput = () => (cta.disabled = !input.value.trim());
    cta.onclick = () => {
      cta.textContent = "Đã thử";
      setTimeout(() => (cta.textContent = "Xem đề xuất"), 1200);
    };
  }
}
main.onclick = (e) => {
  const b = e.target.closest("button");
  if (!b) return;
  if (b.hasAttribute("data-copy"))
    copy(b.parentElement.nextElementSibling.textContent);
  if (b.dataset.token) copy("var(" + b.dataset.token + ")");
  if (b.dataset.symbol)
    copy(
      symbols[b.dataset.symbol].replace(
        "<svg ",
        '<svg width="18" height="18" aria-hidden="true" ',
      ),
    );
  if (b.matches(".ic-choice"))
    b.parentElement
      .querySelectorAll("button")
      .forEach((x) => x.setAttribute("aria-pressed", x === b));
  if (b.id === "reset") {
    main.querySelectorAll(".check input").forEach((x) => (x.checked = false));
    updateCount();
  }
};
main.addEventListener("change", updateCount);
window.addEventListener("hashchange", render);
render();
