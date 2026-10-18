export const ROUTES = {
  home: "/",
  projects: "/projects",
  templates: "/templates",
  workspaceDemo: "/playground",
  login: "/login",
  register: "/register",
  editorDemo: "/editor-demo",
} as const;

export const generationRoute = (projectId: string) => `/projects/${encodeURIComponent(projectId)}/generate`;
export const editorRoute = (projectId: string) => `/projects/${encodeURIComponent(projectId)}/edit`;
