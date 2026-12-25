import { render, screen } from "@testing-library/react";
import { expect, it } from "vitest";
import { ContentPreview } from "./ContentReview";
import type { Review } from "./useContentReview";

it("counts only visible details and never suggests a minimum for source excerpts", () => {
  const review = {
    vi: true,
    saved: { suggestedCharacters: { low: 520, high: 780 } },
    draft: { title: "Công cụ", subtitle: "", sections: [
      { heading: "Mã nguồn", items: [
        { label: "Git", description: "Quản lý phiên bản" },
        { label: "IDE", description: "" },
        { label: "Hidden", description: "Private", excluded: true },
      ] },
      { heading: "Ignored", excluded: true, items: [{ label: "X", description: "Y" }] },
    ] },
  } as unknown as Review;
  const { rerender } = render(<ContentPreview review={review} />);
  const text = () => screen.getByTestId("content-preview").textContent;
  expect(text()).toContain("1/2 ý có diễn giải");
  expect(text()).toContain("520–780");
  expect(text()).not.toContain("Private");
  rerender(<ContentPreview review={{...review, sourceOnly:true}} />);
  expect(text()).not.toContain("520–780");
});
