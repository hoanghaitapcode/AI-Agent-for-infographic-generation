# I2: Web image editing with personal billing

I2 extends the standalone Studio Edit workflow. Select an uploaded PNG/JPEG
(up to 8 MiB) or a version in this artifact, enter an edit prompt, and choose
InfoCraft's GPTi2 or an active personal key for GPTi2, OpenAI, or Gemini. Each
configured personal editor can work with the platform provider unavailable.
Studio's Generate and Edit controls are independent. OpenAI and Gemini Edit
use the configured image model's defaults, not GPTi2 size or quality settings.

## Contract and failure handling

- `POST /api/v1/projects/{id}/artifacts/{artifactId}/images/edit` accepts the
  same optional `imageBilling` selection as Generate. Omission or
  `{"source":"platform"}` preserves existing platform Edit behavior.
  Personal selection is `{"source":"user","provider":"openai","credentialId":"…"}`.
  The request and job payload do not contain the secret.
- `GET /api/v1/capabilities` advertises `imageEdit.available` for system Edit
  and `imageEdit.byokProviders` separately from Generate. A listed provider
  still needs an active key belonging to the signed-in user.
- The job reserves the source and payer before dispatch. Replay with the
  same idempotency key and inputs returns the same job, even if new personal
  jobs have since been disabled or the key revoked. A different source,
  prompt, or payer with the same idempotency key conflicts.
- The worker resolves the stored key immediately before provider dispatch.
  A missing, revoked, wrong-owner, or wrong-provider key never falls back to
  another key or the platform account. GPTi2 High Edit rechecks the key
  before every status request and downloads same-origin result URLs without
  credentials. An uncertain paid outcome is never automatically re-submitted.
- A successful edit creates a new history version, linked to the source version
  when one was selected. It does not change the document until explicit Apply.

## Verification and release

The database tests exercise the four billing paths with disposable PostgreSQL,
real reservation/vault/worker code, and local provider fixtures. The browser
regression exercises the production Studio page with HTTP fixtures. This PR
does not add a migration: existing 00013 (Edit) and 00014 (credentials) are
prerequisites for live personal Edit. Keep personal admissions off during a
mixed API/worker rollout. A live acceptance test still needs an isolated
database and approved provider keys; simulate provider failures without
spending credits. No production or Supabase changes are part of I2.

I3/MCP, Batch billing, broader UI polish, and the GPTi2 High **Generate** path
are outside this change.
