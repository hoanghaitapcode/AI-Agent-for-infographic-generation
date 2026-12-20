import { cleanup, fireEvent, screen } from "@testing-library/react";
import { afterEach, expect, it, vi } from "vitest";
import { renderWithI18n as render } from "@/i18n/testing";
import { PreviewChanges } from "./PreviewChanges";
import type { OutlineDraftContent, PrintItem } from "./api";

afterEach(cleanup);

it("compares proposed pages, reports repeated source text and never applies a cancelled proposal", async () => {
  const ai: PrintItem = {id:"ai", text:"Sân cũ", origin:"ai_enriched", unitIds:[], preservedFactIds:[]};
  const current: OutlineDraftContent = {pages:[{id:"p", title:"Đội bóng", sections:[
    {id:"s", heading:"", text:"", textLabels:[ai], origin:"ai_enriched", unitIds:[], preservedFactIds:[]},
  ]}]};
  const stadium: PrintItem = {id:"new", text:"Sân mới", origin:"source", unitIds:["stadium"], preservedFactIds:[]};
  const content = {pages:[{id:"p", title:"Đội bóng", sections:[]},
    {id:"p2", title:"Sân", sections:[{...current.pages[0].sections[0], id:"s2", textLabels:[stadium]}]}]};
  const preview = vi.fn().mockResolvedValue({content, suggestions:[stadium], duplicates:["Hà Nội"], issues:[]});
  const apply = vi.fn();
  render(<PreviewChanges count={1} current={current} preview={preview} apply={apply} busy={false} />);
  fireEvent.click(screen.getByText("Chia lại trang hoặc bổ sung nguồn"));
  fireEvent.change(screen.getByRole("combobox"), {target:{value:"2"}});
  fireEvent.change(screen.getByRole("textbox"), {target:{value:"Sân mới. Hà Nội"}});
  fireEvent.click(screen.getByText("Xem trước"));
  expect(await screen.findByText(/Đã bỏ qua ý trùng.*Hà Nội/)).toBeDefined();
  expect(screen.getByText("Bản hiện tại")).toBeDefined();
  expect(screen.getByText(/Thay ý AI.*Sân cũ/)).toBeDefined();
  fireEvent.click(screen.getByRole("checkbox"));
  expect(preview).toHaveBeenLastCalledWith(2,"Sân mới. Hà Nội",["stadium"]);
  await screen.findByRole("checkbox", {checked:true});
  fireEvent.click(screen.getByText("Hủy"));
  expect(apply).not.toHaveBeenCalled();
  expect(screen.queryByText("Bản hiện tại")).toBeNull();
});
