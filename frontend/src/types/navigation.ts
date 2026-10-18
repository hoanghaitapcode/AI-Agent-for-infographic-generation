export type NavigationState = { dirty: boolean; busy: boolean };
export type NavigationAttempt = { preventDefault: () => void };
export type PendingNavigation = { kind: "route"; href: string } | { kind: "logout" };
