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

The upstream static detector was also run against frontend source before and
after the main pass: 66 to 59 candidate signals (174 to 183 scanned files,
because BYOK controls are new). These are heuristic counts, not a UX score.
Studio/landing/search inputs already show a focus-within ring despite the
detector flag; the menu click delegation closes native links/buttons and
does not replace them. The outline heading and body controls now have
accessible names independent of their placeholder, including page/section
indices so they are distinguishable. The legacy canvas was not redesigned.

Combined verification: production Next.js build passed. The stacked UI passed
312 Vitest checks. Chromium auth (19) and landing (15) passed; generation (28)
passed after fixing an autosave layout shift found in the first combined run.
Retested the artifact prompt position at 390 and 1440 pixels. The updated
production Studio screenshots were also checked for correct payer text, no
platform price on a personal provider, prompt retention and no horizontal
overflow.
