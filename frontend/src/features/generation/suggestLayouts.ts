import type { ImageLayout } from "@/features/images/api";

type Rule = [string, RegExp, string, string];

const rules: Rule[] = [
  ["comparison-matrix", /ma trận|nhiều tiêu chí|comparison matrix|multiple criteria/, "Đối chiếu nhiều tiêu chí theo hàng và cột.", "Align multiple criteria in rows and columns."],
  ["venn-diagram", /điểm chung|giao nhau|overlap|in common/, "Làm rõ phần chung và phần riêng.", "Highlight shared and distinct traits."],
  ["binary-comparison", /so sánh|đối chiếu|trước và sau|compare|comparison|\bvs\b|versus/, "Đặt hai bên cạnh nhau để đối chiếu.", "Compare two sides directly."],
  ["circular-flow", /chu trình|vòng đời|tuần hoàn|cycle|recurring/, "Nối các giai đoạn lặp lại thành vòng.", "Connect repeating stages in a loop."],
  ["funnel", /phễu|chuyển đổi khách|sàng lọc|funnel|conversion rate/, "Thể hiện số lượng thu hẹp qua từng giai đoạn.", "Show how stages narrow down."],
  ["winding-roadmap", /lộ trình|dòng thời gian|cột mốc|timeline|roadmap|milestones|\b(?:19|20)\d{2}\b[\s\S]*\b(?:19|20)\d{2}\b/, "Sắp các mốc theo thời gian.", "Place milestones in chronological order."],
  ["linear-progression", /quy trình|các bước|bước\s*\d|\d+ bước|→|step by step|\bsteps?\b|process/, "Giữ thứ tự các bước và nối bằng mũi tên.", "Connect steps in reading order."],
  ["dashboard", /doanh thu|thống kê|chỉ số|\bkpi|metrics|revenue|\d\s*%[\s\S]*\d\s*%/, "Đặt số liệu nổi bật cạnh nhãn và đơn vị.", "Emphasize metrics and their units."],
  ["tree-branching", /phân loại|sơ đồ tổ chức|taxonomy|classification|org chart/, "Tách nhóm chính và nhóm con.", "Separate categories and subcategories."],
  ["hierarchical-layers", /phân cấp|kim tự tháp|cấp bậc|hierarchy|pyramid/, "Sắp nội dung theo cấp bậc.", "Arrange levels by rank."],
  ["structural-breakdown", /cấu tạo|mặt cắt|giải phẫu|anatomy|cross.section/, "Chú thích từng bộ phận của tổng thể.", "Label parts of a whole."],
  ["iceberg", /tảng băng|ẩn sâu|bề nổi|iceberg|hidden causes/, "Tách phần dễ thấy và phần ẩn.", "Separate visible and hidden factors."],
  ["bridge", /vấn đề[\s\S]*giải pháp|problem[\s\S]*solution/, "Nối vấn đề với giải pháp.", "Link the problem to its solution."],
  ["isometric-map", /không gian|mặt bằng|isometric|floor plan/, "Thể hiện vị trí giữa các khu vực.", "Show spatial relationships."],
  ["periodic-table", /bảng tuần hoàn|periodic table/, "Gom các mục cùng loại vào ô.", "Group related entries into cells."],
  ["comic-strip", /truyện tranh|comic strip/, "Chia diễn biến thành từng khung.", "Tell the story in panels."],
  ["story-mountain", /cao trào|cốt truyện|story arc|climax/, "Làm nổi bật cao trào câu chuyện.", "Highlight the narrative peak."],
  ["jigsaw", /mảnh ghép|jigsaw|interlocking/, "Thể hiện cách các phần ghép thành tổng thể.", "Show how parts fit together."],
  ["hub-spoke", /kỹ năng|lĩnh vực|trụ cột|ứng dụng|hệ sinh thái|skills|applications|pillars|ecosystem/, "Nối các ý liên quan với chủ đề trung tâm.", "Connect related ideas to one central topic."],
  ["dense-modules", /chi tiết|tra cứu|reference guide|cheat sheet|(?:^\s*\d+[.)]\s.*\n){6}/m, "Gom nhiều chi tiết thành cụm dễ tra cứu.", "Group details for quick reference."],
  ["bento-grid", /./, "Tách các ý thành thẻ dễ đọc.", "Separate ideas into readable cards."],
];

export function suggestLayouts(text: string, layouts: ImageLayout[], vi: boolean) {
  const content = text.trim().normalize("NFC").toLowerCase();
  const suggestions = [];
  for (const [id, pattern, vietnamese, english] of rules) {
    const layout = layouts.find(item => item.id === id);
    if (layout && pattern.test(content)) {
      suggestions.push({ layout, reason: vi ? vietnamese : english });
      if (suggestions.length === 3) break;
    }
  }
  return suggestions;
}
