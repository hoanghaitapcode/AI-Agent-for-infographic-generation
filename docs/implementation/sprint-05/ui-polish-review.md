# InfoCraft UI polish: unslop-anything pass

Scope: public landing and auth, Projects dashboard, workspace navigation,
and Studio generation. Preserve the InfoCraft brand, existing URLs and task
flows. Templates filtering was checked; no Templates feature edit was needed.

- Landing: visible prompt label, real preview control instead of a simulated
  cursor, and room for the Vietnamese mobile placeholder.
- Auth: keep actionable errors above the submit action, not in a temporary
  toast; keep entered values.
- Projects: make no-match search recoverable; keep the reset reachable by
  keyboard. Workspace: visibly labeled mobile Artifacts drawer and inline busy
  announcement rather than an overlay.
- Studio: one platform price estimate near Generate, none for OpenAI/Gemini;
  remove badge/illustration clutter and expose option selection with
  aria-pressed. No provider rules or navigation changes are introduced here.

Actual Chromium screenshots were captured from running Next.js routes, with
synthetic credentials/account/error fixtures where applicable. Verified Studio
desktop/light and 390px mobile/dark, Projects keyboard reset, workspace drawer
keyboard/focus, and a Templates filter check on tablet. Targeted public
Playwright, workspace tests, and Studio lifecycle tests passed on the review
worktrees. Browser performance was not profiled; this is not a full
accessibility certification or deployment/live provider confirmation.
