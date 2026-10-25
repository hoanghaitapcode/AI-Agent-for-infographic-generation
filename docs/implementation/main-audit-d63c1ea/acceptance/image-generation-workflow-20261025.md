# Image generation studio acceptance — 2026-10-25

Scope: complete the existing generation studio while preserving its two-card layout. The unpublished unified workspace experiment was discarded. This branch starts at main `696956d2aa186d8cc510021cee990dba6ee3e442` and does not include the R11 editor branch or modify PR #40.

Implementation: `6e297f4`.

## Behavior

- Enhancement and enqueue release controls after 15 seconds even when transport ignores cancellation. An uncertain enqueue retains the exact payload and idempotency key for explicit retry.
- A status read stops after 10 seconds. Recovery reads the known job without creating another generation request.
- Logout/session changes invalidate pending generation operations and late results; the current user's entered prompt is retained on expiry. A different verified user clears the prior workspace state.
- Generation/status responses validate the expected project, target, revision, status, and optional artifact/request key before exposing an applicable result.
- Mock notices use the job's explicit providerMode rather than guessing from an opaque provider ID.
- Apply errors appear inside the confirmation dialog, preserving prompt and preview after a conflict.

## Evidence

The unchanged working tree subsequently committed as `6e297f4` passed:

| Check | Result |
| --- | --- |
| ESLint, Next typegen, TypeScript, production build | PASS |
| Vitest | 240/240, including 9 new studio lifecycle cases |
| Production browser | 57/57: auth 18, landing 14, generation 25 |
| Strict fixture policy | PASS inside the owned production-server runner |
| Server readiness / cleanup | ready=true, stopped=true |

Lifecycle regressions were first observed failing for held enhancement/enqueue/status requests, logout with a late job response, provider-mode identification, and mismatched artifact/request identity. Each now passes through GenerationPage and the HTTP adapters using fake timers. Browser coverage exposed an apply error hidden behind the modal; the dialog now displays the error.

New browser cases cover refine/undo, download, explicit cancel/confirm apply, reload, conflict without automatic replay, and GET-only recovery after 503. Layout cases check 390/768/1440/1920 pixels in VI/EN and light/dark, with no horizontal overflow or hydration/i18n errors. Screenshots are generated from the actual production artifact route with synthetic HTTP data.

An extra direct invocation of fixture-policy.test.mjs without its server failed with connection refused; this is a runner invocation error, not a passing guard check. The complete browser runner subsequently passed the guard with its owned server. Inventory-only regressions passed 2/2.

## Limits

Browser evidence uses strict declared HTTP fixtures, not a live provider or database. No paid provider request or local Docker database was started. Required backend/database CI gates remain enabled. Dependency installation reported 8 existing advisories (2 moderate, 5 high, 1 critical); no dependency or lockfile changes are included.

Existing editor links and tabs from main remain; this change adds no editor or unified workspace. No database migration, API contract change, or automatic merge is included.
