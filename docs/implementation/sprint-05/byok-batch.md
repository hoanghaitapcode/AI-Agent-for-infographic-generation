# Web Batch: one billing selection per approved outline run

## API and lifecycle

- GET `.../planning/workspace` exposes `generationBatch.providerMode` for
  the platform and optional `generationBatch.byokProviders` for personal
  Generate executors. `enabled` requires the ordinary planning/outline
  dependencies and at least one usable source. Availability does not prove
  ownership of an active credential.
- POST `.../planning/generation-batches` accepts Studio's optional
  `imageBilling`. Omitted or `{"source":"platform"}` retains the prior
  hash and response. A personal example is
  `{"source":"user","provider":"openai","credentialId":"<credential UUID>"}`;
  `gpti2` and `gemini` are supported too. Never submit a raw key here.
  Personal responses expose that selection only to the owner and use
  `providerMode: "real"`. There is no payer override on controls or Apply.
- Authorize scope and replay before mutable admission gates. Reusing the
  same start key with different billing yields 409 `idempotency_conflict`.
  New requests reject malformed billing (400), unsupported or disabled
  sources (503 `generation_unavailable`) and foreign, mismatched or revoked
  credentials (404 `image_credential_not_found`) before allocating outputs.
  A new start checks credential metadata under a share lock. The image
  service checks vault availability on new page reservations and resolves
  the key at dispatch. No provider contact takes place at start.
- Batch billing stays fixed across reopens, coordinator restarts, lost
  reservation responses and explicit page retries. A revoked credential
  blocks subsequent submissions; it cannot cancel a provider call already
  sent. A page with unknown provider outcome is observed, never resubmitted
  automatically. To change payer, reconcile the current job first and
  explicitly start a new batch after the active one ends. Apply remains manual.

## Rollout and rollback

1. Verify Goose history and schema through 00019, including
   `generation_batch_pages.layout_id`. Apply 00020 before deploying this
   API. Existing rows default to platform. Confirm all batch readers and
   writers use this schema.
2. Keep `IMAGE_BYOK_BATCH_ENABLED=false` (default) until **all** API
   instances, coordinators and workers have been upgraded and all old
   binaries have stopped. An old coordinator does not understand personal
   billing and could submit on the platform. Do not mix coordinator versions
   once personal runs exist.
3. Check normal startup with approved outlines wired, planning enabled,
   the shared encrypted credential keyring, worker, provider models and
   `IMAGE_BYOK_ENABLED=true`. Then opt in with
   `IMAGE_BYOK_BATCH_ENABLED=true`. Test with approved accounts only.
4. Turn off the batch flag to reject new personal batches. Leave the global
   image admission, keyring and executors configured while draining accepted
   runs; disabling global admission can block new page jobs. Never substitute
   a platform key. Stay on a billing-aware version while runs can resume.
   Migration Down refuses to discard personal batch history.

`TestIntegrationBatchBYOK` uses an isolated PostgreSQL database, the real
vault, image job repository and worker, a fixture outline and fake provider
executors. It is not a live provider or deployment check.
