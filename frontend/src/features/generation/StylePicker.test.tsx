import { render, screen, fireEvent } from "@testing-library/react";
import { NextIntlClientProvider } from "next-intl";
import { expect, test, vi } from "vitest";
import { StylePicker } from "./StylePicker";

test("an unavailable catalog preserves the selection until the user clears it", () => {
  const change = vi.fn();
  render(<NextIntlClientProvider locale="vi" messages={{}}>
    <StylePicker disabled={false} value="chalkboard" onChange={change} />
  </NextIntlClientProvider>);
  expect(change).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "Bỏ phong cách" }));
  expect(change).toHaveBeenCalledWith(undefined);
});
