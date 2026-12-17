import type { LayoutSelection } from "@/features/images/api";

export type ImageDraft = LayoutSelection & { prompt: string };

export function selectionOf(value: LayoutSelection): LayoutSelection {
  return { ...(value.styleId && { styleId: value.styleId }), layoutId: value.layoutId, variantId: value.variantId };
}

// Frozen output of layoutSuffix at 56bd658, before drafts stored selection
// separately. Never infer metadata from arbitrary text or a changing API catalog.
const legacySelections = new Map<string, LayoutSelection>([
  ["[Layout: bento-grid] Chia nội dung thành các thẻ trên lưới, mỗi nhóm một thẻ, đọc từ trái sang phải rồi xuống dưới.", { layoutId: "bento-grid" }],
  ["[Layout: linear-progression] Xếp các bước theo thứ tự trên một trục, đánh số và nối các bước liên tiếp bằng mũi tên.", { layoutId: "linear-progression" }],
  ["[Layout: linear-progression] [Variant: timeline] Xếp các mốc theo thời gian trên một trục, ghi ngày cạnh từng sự kiện.", { layoutId: "linear-progression", variantId: "timeline" }],
  ["[Layout: linear-progression] [Variant: process] Đánh số các bước, nối theo thứ tự bằng mũi tên, mỗi bước có biểu tượng hành động.", { layoutId: "linear-progression", variantId: "process" }],
  ["[Layout: winding-roadmap] Đặt từng mốc theo thứ tự trên một đường uốn lượn, ghi nhãn ngay cạnh mốc.", { layoutId: "winding-roadmap" }],
  ["[Layout: binary-comparison] Chia hai cột cân đối, đặt mỗi đối tượng một bên và căn các tiêu chí tương ứng cùng hàng.", { layoutId: "binary-comparison" }],
  ["[Layout: binary-comparison] [Variant: before-after] Chia đôi, bên trái là trước, bên phải là sau, dùng mũi tên thể hiện thay đổi.", { layoutId: "binary-comparison", variantId: "before-after" }],
  ["[Layout: binary-comparison] [Variant: a-vs-b] Đặt A bên trái, B bên phải, căn các tiêu chí tương ứng cùng hàng.", { layoutId: "binary-comparison", variantId: "a-vs-b" }],
  ["[Layout: binary-comparison] [Variant: pro-con] Chia hai cột cân đối, ưu điểm bên trái, nhược điểm bên phải, dùng dấu cộng và trừ.", { layoutId: "binary-comparison", variantId: "pro-con" }],
  ["[Layout: dashboard] Đặt các số liệu chính trong ô lớn kèm nhãn, đơn vị và ngữ cảnh gốc. Không tự suy ra tỷ lệ.", { layoutId: "dashboard" }],
  ["[Layout: comparison-matrix] Dùng bảng, mỗi cột một đối tượng, mỗi hàng một tiêu chí. Chỉ điền dữ liệu có trong nguồn.", { layoutId: "comparison-matrix" }],
  ["[Layout: hierarchical-layers] Xếp các cấp thành tầng, cấp cao nhất ở trên, ghi nhãn từng tầng.", { layoutId: "hierarchical-layers" }],
  ["[Layout: hierarchical-layers] [Variant: pyramid] Xếp các tầng thành kim tự tháp thẳng đứng, cấp cao nhất ở đỉnh.", { layoutId: "hierarchical-layers", variantId: "pyramid" }],
  ["[Layout: hierarchical-layers] [Variant: concentric] Vẽ các vòng đồng tâm, từ lõi ra ngoài theo mức độ ảnh hưởng.", { layoutId: "hierarchical-layers", variantId: "concentric" }],
  ["[Layout: tree-branching] Đặt chủ đề ở gốc, nối các nhánh con theo quan hệ phân loại.", { layoutId: "tree-branching" }],
  ["[Layout: hub-spoke] Đặt chủ đề chính ở giữa, các ý liên quan bao quanh và nối vào tâm.", { layoutId: "hub-spoke" }],
  ["[Layout: structural-breakdown] Minh họa từng bộ phận của tổng thể bằng hình tách lớp và đường dẫn nhãn.", { layoutId: "structural-breakdown" }],
  ["[Layout: structural-breakdown] [Variant: exploded] Tách các bộ phận ra quanh vật thể, nối nhãn và thể hiện vị trí lắp ghép.", { layoutId: "structural-breakdown", variantId: "exploded" }],
  ["[Layout: structural-breakdown] [Variant: cross-section] Vẽ mặt cắt qua vật thể, ghi nhãn các lớp và thành phần bên trong.", { layoutId: "structural-breakdown", variantId: "cross-section" }],
  ["[Layout: iceberg] Chia hình thành phần nổi và phần chìm để phân biệt biểu hiện và yếu tố ẩn.", { layoutId: "iceberg" }],
  ["[Layout: bridge] Đặt vấn đề và đích đến ở hai đầu, các bước giải quyết trên cầu nối.", { layoutId: "bridge" }],
  ["[Layout: funnel] Xếp các giai đoạn lọc từ rộng đến hẹp, giữ đúng thứ tự và giá trị gốc.", { layoutId: "funnel" }],
  ["[Layout: isometric-map] Trình bày các khu vực theo phối cảnh đẳng cự, ghi nhãn cạnh từng khu vực.", { layoutId: "isometric-map" }],
  ["[Layout: periodic-table] Xếp các mục thành lưới ô đều, nhóm theo loại và dùng màu phân biệt nhóm.", { layoutId: "periodic-table" }],
  ["[Layout: comic-strip] Chia thành các khung truyện liên tiếp theo trình tự sự kiện, giữ lời dẫn ngắn gọn.", { layoutId: "comic-strip" }],
  ["[Layout: story-mountain] Sắp các sự kiện trên đường dốc tăng đến cao trào rồi hạ xuống kết thúc.", { layoutId: "story-mountain" }],
  ["[Layout: jigsaw] Đặt mỗi thành phần trên một mảnh ghép, nối các phần thành tổng thể.", { layoutId: "jigsaw" }],
  ["[Layout: venn-diagram] Dùng các vòng tròn giao nhau, đặt đặc điểm chung vào vùng giao và đặc điểm riêng ở ngoài vùng giao.", { layoutId: "venn-diagram" }],
  ["[Layout: circular-flow] Xếp các giai đoạn quanh vòng tròn, nối theo chiều mũi tên và quay về điểm đầu.", { layoutId: "circular-flow" }],
  ["[Layout: dense-modules] Chia thành các cụm thông tin nhỏ có tiêu đề rõ, căn lưới và giữ khoảng cách dễ đọc.", { layoutId: "dense-modules" }],
  ["[Layout: dense-modules] [Variant: coordinate-labeled] Gắn mã tọa độ cho từng cụm, dùng thước và vạch trục để định vị.", { layoutId: "dense-modules", variantId: "coordinate-labeled" }],
  ["[Layout: dense-modules] [Variant: grid-cell] Chia cụm thành các ô chữ nhật căn thẳng, phân cách bằng nét đậm.", { layoutId: "dense-modules", variantId: "grid-cell" }],
  ["[Layout: dense-modules] [Variant: free-flowing] Sắp các cụm lớn nhỏ như trang tạp chí, dùng khung chấm và mũi tên liên kết.", { layoutId: "dense-modules", variantId: "free-flowing" }],
]);

export function readImageDraft(value: ImageDraft): ImageDraft {
  const { prompt, layoutId, variantId } = value;
  const style = value.styleId ? { styleId: value.styleId } : {};
  if (layoutId || variantId) return { ...style, prompt, layoutId, variantId };
  const start = prompt.lastIndexOf("\n\n[Layout: ");
  if (start < 0) return { ...style, prompt };
  const selection = legacySelections.get(prompt.slice(start + 2));
  return selection ? { ...style, prompt: prompt.slice(0, start), ...selection } : { ...style, prompt };
}
