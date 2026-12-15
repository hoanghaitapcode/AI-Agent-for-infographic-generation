const SESSION_CHANGE = "infocraft:session-change";
const ANALYSIS_LOGOUT = "infocraft:analysis:logout";
const ANALYSIS_BACKUP = "infocraft:analysis:";

export function analysisLogoutMarker() {
  try { return window.localStorage.getItem(ANALYSIS_LOGOUT); } catch { return null; }
}

export function announceSessionChange(loggedOut = false) {
  if (typeof window === "undefined") return;
  const value = `${loggedOut ? "logout" : "login"}:${Date.now()}:${Math.random()}`;
  if (loggedOut) {
    try {
      for (let index = window.sessionStorage.length - 1; index >= 0; index--) {
        const key = window.sessionStorage.key(index);
        if (key?.startsWith(ANALYSIS_BACKUP)) window.sessionStorage.removeItem(key);
      }
      window.localStorage.setItem(ANALYSIS_LOGOUT, value);
    } catch { /* The active workspace still receives the session-change event. */ }
  }
  window.dispatchEvent(new CustomEvent(SESSION_CHANGE, { detail: value }));
  try { window.localStorage.setItem(SESSION_CHANGE, value); } catch { /* Session changes still work in this tab. */ }
}

export function observeSessionChanges(callback: (loggedOut: boolean, source: "local" | "remote") => void) {
  const sameTab = (event: Event) => callback((event as CustomEvent<string>).detail.startsWith("logout:"), "local");
  const anotherTab = (event: StorageEvent) => {
    if (event.key === SESSION_CHANGE && event.newValue) callback(event.newValue.startsWith("logout:"), "remote");
  };
  window.addEventListener(SESSION_CHANGE, sameTab);
  window.addEventListener("storage", anotherTab);
  return () => {
    window.removeEventListener(SESSION_CHANGE, sameTab);
    window.removeEventListener("storage", anotherTab);
  };
}
