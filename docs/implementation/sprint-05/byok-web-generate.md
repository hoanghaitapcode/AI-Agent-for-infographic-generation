# BYOK M1: Web image generation
The four foundation PRs are already in main. This integration enables Web
Generate only; deploying other BYOK paths is out of scope.

- Keep `IMAGE_BYOK_ENABLED=false` (default) until the migration is applied and
  all old workers have been replaced. Supply `IMAGE_CREDENTIAL_KEY_VERSION` and
  `IMAGE_CREDENTIAL_KEYS` via secret management; optionally enable
  `OPENAI_IMAGE_MODEL` and `GEMINI_IMAGE_MODEL`.
- The vault migration is 00014 after the main migrations 00011/00012 and the
  00013 reserved for PR #75. Before applying to a shared DB, verify its Goose
  ledger and confirm old draft migration 00010 **was not applied**. If it was,
  reconcile with the schema owner; do not run both versions or drop the vault.
  On shared DBs, apply 00013 before 00014, or agree on an ordered new version
  for the still-unapplied migration before rollout. Plain Goose can reject a
  lower pending version after a higher one is recorded.
- For rollback, first set `IMAGE_BYOK_ENABLED=false` across the current fleet
  while retaining vault/executor settings: same-key replays and reserved job
  dispatch still work so you can drain or cancel remaining private jobs. Only
  after they are gone may an old binary resume consuming the queue. Never
  change the payer for an outstanding job.
- GPTi2 personal mode requires an inline image result. Until its staging
  contract is confirmed, do not follow upstream-provided result URLs in
  personal mode.
- PostgreSQL tests use synthetic credentials. Browser tests use HTTP fixtures.
  Four live staging generations are still needed for M1 acceptance.
- Editing (TV1 handoff), batch billing and MCP (TV4 handoff) are not enabled by
  this PR. The UI-only polish branch is separate.
