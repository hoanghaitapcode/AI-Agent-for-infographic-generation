import type { NavigationAttempt, NavigationState } from "@/types/navigation";

export type HomeContextValue = {
  userId?: string;
  query: string;
  setQuery: (query: string) => void;
  guardNavigation: (event: NavigationAttempt, href: string) => void;
  reportNavigationState: (state: NavigationState) => void;
};
