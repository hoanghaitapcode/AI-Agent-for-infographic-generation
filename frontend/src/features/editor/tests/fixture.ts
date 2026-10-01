import example from "../../../../../docs/contracts/fixtures/document-example.json";
import type { DocumentSpec } from "../types";

export const fixture = (): DocumentSpec => structuredClone(example as DocumentSpec);
export const titled = (source: DocumentSpec, text: string): DocumentSpec => ({
  ...structuredClone(source),
  elements: source.elements.map((element) => element.kind === "text" ? { ...element, text } : structuredClone(element)),
});
export function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason?: unknown) => void;
  const promise = new Promise<T>((yes, no) => { resolve = yes; reject = no; });
  return { promise, resolve, reject };
}
