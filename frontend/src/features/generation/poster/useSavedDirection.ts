import { useEffect, useState } from "react";
import { planningApi, type Direction } from "../planning/api";
import { directionPalettes, directionStyles } from "../planning/presets";

// Planning is optional. Offer the saved choice without applying it over an
// existing draft or starting a new analysis, outline or image request.
export function useSavedDirection(projectId: string, artifactId: string, session: number | null) {
  const [saved, setSaved] = useState<{ session: number; direction: Direction }>();
  useEffect(() => {
    if (session === null) return;
    const api = planningApi({ projectId, artifactId });
    let current = true;
    const load = async () => {
      const { workspace } = await api.workspace();
      if (!current || workspace.projectId !== projectId || workspace.artifactId !== artifactId ||
        !workspace.directionSetId || !workspace.directionId) return;
      const { directionSet } = await api.directions(workspace.directionSetId);
      if (!current || directionSet.id !== workspace.directionSetId || directionSet.projectId !== projectId ||
        directionSet.artifactId !== artifactId || directionSet.analysisId !== workspace.analysisId ||
        directionSet.briefId !== workspace.briefId) return;
      const direction = directionSet.options.find(item => item.id === workspace.directionId);
      if (direction && directionStyles.includes(direction.style) && directionPalettes.includes(direction.palette)) {
        setSaved({ session, direction });
      }
    };
    void load().catch(() => { /* Keep the manual picker available offline. */ });
    return () => { current = false; };
  }, [projectId, artifactId, session]);
  return saved?.session === session ? saved.direction : undefined;
}
