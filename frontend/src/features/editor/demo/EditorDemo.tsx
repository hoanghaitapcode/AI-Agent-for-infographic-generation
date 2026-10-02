"use client";

import { useMemo } from "react";
import { EditorHost } from "../components/EditorHost";
import { createDemoAPI } from "./demo-api";

export function EditorDemo() {
  const api = useMemo(() => createDemoAPI(), []);
  return <EditorHost projectId="demo" api={api} demo />;
}
