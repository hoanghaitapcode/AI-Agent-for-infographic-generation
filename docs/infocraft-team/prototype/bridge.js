// Transfer the proposal's measured layout to editable canvas coordinates.
function captureProposal() {
  const root = paper.getBoundingClientRect(),
    k = 800 / root.width;
  const rect = (e) => {
    const r = e.getBoundingClientRect();
    return {
      x: (r.left - root.left) * k,
      y: (r.top - root.top) * k,
      w: r.width * k,
      h: r.height * k,
    };
  };
  const list = [],
    boxes = [];
  function textLayer(el, tone = 1) {
    if (!el || !el.textContent || !el.offsetWidth) return;
    const style = getComputedStyle(el),
      r = rect(el);
    const font = style.fontFamily.includes("Georgia")
      ? 0
      : style.fontFamily.includes("Book")
        ? 2
        : 1;
    list.push({
      type: "text",
      text: el.textContent,
      x: r.x,
      y: r.y,
      w: r.w,
      size: (parseFloat(style.fontSize) * 800) / 560,
      font,
      align:
        style.textAlign === "left" || style.textAlign === "start"
          ? "left"
          : "center",
      bold: +style.fontWeight >= 600,
      tone,
      fitHeight: r.h,
    });
  }
  const ref = paper.querySelector(".reference");
  if (ref) {
    const r = rect(ref);
    list.push({
      type: "photo",
      src: ref.getAttribute("src"),
      x: r.x,
      y: r.y,
      w: r.w,
      ratio: r.h / r.w,
    });
  }
  const folio = paper.querySelector(".folio"),
    img = paper.querySelector(".plant img");
  for (const el of folio.querySelectorAll("strong")) textLayer(el);
  if (img?.offsetWidth) {
    const r = rect(img);
    list.push({
      type: "plant",
      x: r.x,
      y: r.y,
      w: r.w,
      mono: state.art === 1,
      soft: state.look === "storybook-watercolor",
    });
  }
  for (const note of paper.querySelectorAll(".note")) {
    if (state.layout === 2 || state.variant) boxes.push(rect(note));
    textLayer(note.querySelector("b"), 2);
  }
  for (const el of paper.querySelectorAll(".copy")) textLayer(el);
  const caption = paper.querySelector(".caption");
  if (caption) {
    textLayer(caption.querySelector("span"), 2);
  }
  const sheet = {
    title: state.data.title,
    layout: state.layout,
    look: state.look,
    modern: state.font,
    method: state.method,
    height: Math.round(root.height * k),
    boxes,
    top: rect(folio),
    bottom: caption ? rect(caption).y : null,
    sun: img?.offsetWidth ? rect(paper.querySelector(".sun")) : null,
  };
  const version = {
    sheet,
    palette: state.color,
    list: state.method ? [] : list,
  };
  if (state.method) version.source = list;
  return version;
}
function finishGeneration() {
  if (!document.body.classList.contains("busy")) return;
  try {
    const version = captureProposal();
    const historyKey = "flow.workspace." + artifact;
    const file = JSON.parse(
      sessionStorage.getItem(historyKey) || '{"versions":[]}',
    );
    version.id = crypto.randomUUID();
    file.index = file.versions.push(version) - 1;
    sessionStorage.setItem(historyKey, JSON.stringify(file));
    setGenerating(false);
    location.href =
      "workspace.html?draft=" + artifact + "&result=" + version.id;
  } catch (e) {
    setGenerating(false);
    modal(
      "Chưa tạo được phiên bản",
      "Bản thảo vẫn còn. Hãy thử lại với ít dữ liệu hơn.",
    );
  }
}
