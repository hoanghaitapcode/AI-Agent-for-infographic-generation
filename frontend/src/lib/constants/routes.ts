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
export const projectRoute = (projectId: string) => `/projects/${encodeURIComponent(projectId)}`;
export const artifactRoute = (projectId: string, artifactId: string) => `${projectRoute(projectId)}/artifacts/${encodeURIComponent(artifactId)}`;
