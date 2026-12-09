# BYOK M1: Web image generation
Start with the four foundation PRs. The feature stack exists for isolated
integration review and is not a release instruction.

- Opt in with `IMAGE_CREDENTIAL_KEY_VERSION` and `IMAGE_CREDENTIAL_KEYS`
  supplied by secret management; use the optional `OPENAI_IMAGE_MODEL` and
  `GEMINI_IMAGE_MODEL` to make the configured providers available.
- Apply the credentials migration before enabling the feature. Verify number
  00010 against your merge queue and reserve it with the other migration owners.
- Upgrade/drain old workers before enabling personal billing; old binaries do
  not understand the private binding marker. Before rolling back to an old
  binary, disable new private submissions and drain/cancel outstanding private
  jobs on the current fleet. Never switch the payer for an outstanding job.
- GPTi2 personal mode requires an inline image result. Until its staging
  contract is confirmed, do not follow upstream-provided result URLs in
  personal mode.
- PostgreSQL tests use synthetic credentials. Browser tests use HTTP fixtures.
  Four live staging generations are still needed for M1 acceptance.
- Editing (TV1 handoff), batch billing and MCP (TV4 handoff) are not enabled by
  this PR. The UI-only polish branch is separate.
