# InfoCraft TV2: BYOK review and integration order

Base: `c4d82a3b1befbc3aad98ccd001b38b55eeba307f`. Use one PR per foundational branch,
each against `main`. These packages are additive and do not enable BYOK by themselves.

| Branch | Owns | Does not own |
|---|---|---|
| `codex/tv2-byok-00-contract` | `backend/internal/images/imagebilling/`, this document | HTTP registration and dispatch |
| `codex/tv2-byok-01-credential-vault` | `backend/internal/images/credentials/` | Production storage and route registration |
| `codex/tv2-byok-02-provider-adapters` | `backend/internal/images/byokprovider/` | GPTi2/worker wiring |
| `codex/tv2-byok-03-web-controls` | `frontend/src/features/image-billing/` | Studio wiring and request lifecycle |

After review/merge, cut **`codex/tv2-byok-04-web-generate`** from the merged
main. Only its integration owner edits shared app files: Go handler/router,
service, worker/executor, config, migrations, generated SQL, and frontend
Studio, job workflow, API client and locales. Agree the credential migration
number with other contributors before committing it. Never force-push shared
branches. Do not open an integration PR against an unmerged feature branch.

## Web Generate gate (M1)

1. Add owner-scoped credential storage and add/list/revoke routes under current
   auth. Persist ciphertext and key version; list metadata only. No API key in
   the job, logs, traces, error response or snapshot. Never capture production
   credentials in tests.
2. Validate imageBilling shape and owner/artifact scope before idempotent job
   lookup. A matching job is replayed before checking current billing
   availability or revocation; a changed binding, dimensions, or quality under
   the same request key conflicts. Preserve old platform jobs and their legacy
   matching behavior, without permitting a private request to replay one.
   Freeze the normalized non-secret binding with the request and its UI retry.
3. Enforce credential state for new dispatch; build provider calls per job.
   Do not mutate a shared adapter credential. Start the worker and allow valid
   BYOK with platform GPTi2 disabled. Do not switch billing source on failure
   or resend a paid request whose upstream outcome is unknown.
4. Wire localized Studio controls and account-scoped key management. Preserve
   prompt on errors, reset selected key on account switch and only render
   GPTi2 estimates for GPTi2 sources. No navigation or brand redesign.
5. Run Go provider/credential/reservation tests, DB migrations and integration
   tests, frontend workflow tests, and keyboard/mobile Studio checks. Test
   replay after revocation, concurrent account separation, and default-off
   BYOK. Run four staging generations with approved test credentials before
   calling M1 complete; fixture-only coverage is not a staging result.

## Later PRs

- **I2** (`codex/tv2-byok-05-edit`): depends on TV1's edit route, form and
  GPTi2 edit call. Uses the same dispatch path and verifies four billing
  sources with an uploaded image.
- **Batch** (`codex/tv2-byok-06-batch`): freezes the selected binding into
  each batch's snapshot and each emitted job; verify after worker restart.
- **I3**: TV4 owns MCP wiring; hand off the existing validated billing
  contract/resolver. TV3 owns image-version completion and history.
