export const ROUTES = {
  home: "/",
  projects: "/projects",
  templates: "/templates",
  agents: "/agents",
  login: "/login",
  register: "/register",
} as const;

export const generationRoute = (projectId: string) => `/projects/${encodeURIComponent(projectId)}/generate`;
export const projectRoute = (projectId: string) => `/projects/${encodeURIComponent(projectId)}`;
export const artifactRoute = (projectId: string, artifactId: string) => `${projectRoute(projectId)}/artifacts/${encodeURIComponent(artifactId)}`;
