import { act, renderHook } from "@testing-library/react";
import { expect, it, vi } from "vitest";
import { useStudioSave } from "./useStudioSave";

it("debounces edits, follows a delayed ACK with the latest undo and deduplicates flush", async () => {
  vi.useFakeTimers();
  try {
    let finish!: () => void;
    const write = vi.fn(async ({prompt}: {prompt: string}) => {
      if (prompt === "B") await new Promise<void>(resolve => { finish = resolve; });
      return {prompt};
    });
    const initial = {prompt: "A"};
    const {result, rerender} = renderHook((prompt: string) => useStudioSave({prompt}, initial, write), {initialProps:"A"});
    rerender("discard");
    rerender("B");
    await act(() => vi.advanceTimersByTimeAsync(1999));
    expect(write).not.toHaveBeenCalled();
    await act(() => vi.advanceTimersByTimeAsync(1));
    rerender("A");
    await act(async () => { finish(); await result.current.flush(); });
    await result.current.flush();
    expect(write.mock.calls.map(([draft]) => draft.prompt)).toEqual(["B", "A"]);
    expect(result.current.dirty).toBe(false);
  } finally { vi.useRealTimers(); }
});

it("releases the queue after a network error and retries the newest edit", async () => {
  const initial = {prompt: "A"};
  const write = vi.fn(async (draft: typeof initial) => draft).mockRejectedValueOnce(new Error("offline"));
  const {result, rerender} = renderHook((prompt: string) => useStudioSave({prompt}, initial, write), {initialProps:"B"});
  await act(async () => { expect(await result.current.flush()).toBe(false); });
  expect(result.current).toMatchObject({dirty:true, savingPrompt:false, draftError:true});
  rerender("C");
  await act(async () => { expect(await result.current.flush()).toBe(true); });
  expect(write).toHaveBeenLastCalledWith({prompt:"C"});
  expect(result.current.dirty).toBe(false);
});
