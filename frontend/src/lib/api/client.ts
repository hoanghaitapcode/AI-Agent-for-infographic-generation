export const API_BASE = "http://localhost:18080/api/v1";

export async function fetchApi(endpoint: string, options: RequestInit = {}) {
  const url = `${API_BASE}${endpoint}`;
  const response = await fetch(url, {
    ...options,
    headers: {
      "Content-Type": "application/json",
      ...options.headers,
    },
  });

  if (!response.ok) {
    const errorData = await response.json().catch(() => ({}));
    throw new Error(errorData.error?.message || `API error: ${response.status}`);
  }

  // Handle blob responses (for SVG export)
  if (options.headers && (options.headers as Record<string, string>)["Accept"] === "image/svg+xml") {
    return response.text();
  }

  if (options.headers && (options.headers as Record<string, string>)["Accept"]?.startsWith("image/")) {
    return response.blob();
  }

  return response.json();
}
