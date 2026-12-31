# I2: Web image editing with personal billing

I2 extends the standalone Studio Edit workflow. Select an uploaded PNG/JPEG
(up to 8 MiB) or a version in this artifact, enter an edit prompt, and choose
InfoCraft's GPTi2 or an active personal key for GPTi2, OpenAI, or Gemini. Each
configured personal editor can work with the platform provider unavailable.
Studio's Generate and Edit controls are independent. OpenAI and Gemini Edit
use the configured image model's defaults, not GPTi2 size or quality settings.

## Regional edits

Select an image, choose a tool and drag over the preview. Drag again to add
up to eight numbered areas. Remove a single area or clear all selections
for a whole-image edit. Use the displayed numbers in the shared prompt. Keyboard users can focus the
image, press Enter, move with the arrows, resize with Shift + arrows and
clear with Escape.

The optional field `"region":{"left":2500,"top":2500,"right":7500,"bottom":7500}`
selects the center half of each axis. Coordinates are integers from 0 through
10000 relative to the top left. Each end must exceed its start. The worker
rounds the bounding box outward to source pixels. Include `shape` inside
`region` for a square, circle, ellipse or freehand contour. Omitting it selects
a rectangle. The client locks the aspect ratio for circles and squares in
display pixels. A freehand selection carries 3–512 ordered `{x,y}` points in
the same coordinate space. Its bounding box must match those points exactly.
The last point connects to the first, with even-odd fill at crossings.

For multiple areas, the first region contains an optional `additional` array
of up to seven more regions. Nested groups are invalid. The worker builds
one crop and a union mask, preserving gaps and editing overlaps once. One
job sends one source image regardless of the number of selections.

For the platform GPTi2 gpt-image-2 model, capabilities expose edit defaults.
The UI estimates one output at the configured quality, plus 60 VND for one
source. Regional edits use 1024x1024. Whole-image edits use the configured
size. Long prompt surcharges are excluded. See [GPTi2 pricing](https://gpti2.store/).

The worker includes nearby context and pads narrow
images to square. It sends one PNG up to 1024 pixels per side with a localized
instruction. The job stores the original prompt and rectangle. Deploy workers
before enabling the new client so older workers cannot ignore the rectangle.

- [OpenAI GPT Image](https://developers.openai.com/api/docs/guides/image-generation)
  receives a matching PNG mask with transparent pixels inside the selection.
- [Gemini](https://ai.google.dev/gemini-api/docs/image-generation) uses semantic
  masking with the crop and text instruction.
- [GPTi2](https://gpti2.store/) uses the same crop and text strategy with the
  asynchronous multipart edit endpoint for both personal and platform keys.

The worker scales the response into its original position and writes only
inside the selected shape. Model alignment within the selection can vary. The
merged PNG still has to fit configured image limits. The key identifies the
billing credential. The server chooses the configured image model for that
provider. Models must accept an input image for this workflow.

## Multi-reference AI edits

Without references, the regional crop workflow above still applies. With
references, select one to seven PNG or JPEG files (up to 8 MiB each) and
choose a distinct numbered area per file. Other areas use text instructions.
The first region carries the assignments in upload order. Older requests
without regionNumbers require one asset per area in region order.

```json
"composition": { "mode": "references", "assetIds": ["<asset-a>", "<asset-b>"], "regionNumbers": [3, 1] }
```

The API checks project ownership, cardinality and order. Legacy direct and
precomposed jobs are rejected to avoid silently changing the billing mode.
The original infographic is image 1. Each subsequent image is sent separately
and is mapped to its numbered region in the prompt. GPTi2 and OpenAI send
ordered multipart image[] files. OpenAI also sends a full-size mask for the
first image. Gemini sends separate image blocks. The output is scaled to
the source bounds and clipped to the union of the selected regions.

For the default GPTi2 1K low setting, the estimate is 50 VND plus 60 VND per
input image including the infographic. Zero, one and two references cost an
estimated 110, 170 and 230 VND respectively, excluding long prompts. Regional
edits with references use the closest supported 1K aspect ratio. Personal
key charges depend on the provider.

Deploy the API and workers together. Multi-reference reservations use a
temporary references:pending lease so upgraded workers can immediately claim
them on a shared queue. The separate referenceSourceAssetId field prevents
legacy workers from submitting just the original if the initial lease expires.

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
  region, prompt, or payer with the same idempotency key conflicts.
- The worker resolves the stored key immediately before provider dispatch.
  A missing, revoked, wrong-owner, or wrong-provider key never falls back to
  another key or the platform account. GPTi2 Edit rechecks the key
  before every status request and downloads same-origin result URLs without
  credentials. An uncertain paid outcome is never automatically re-submitted.
- A successful edit creates a new history version, linked to the source version
  when one was selected. It does not change the document until explicit Apply.

## Recovering GPTi2 edits

All qualities use `POST /v1/images/jobs/edits` with the original operation's
`Idempotency-Key`. The worker records the accepted ID in `jobs.provider_job_id`
and transitions to `edit_polling` under its current lease before polling.
After a restart or interrupted download, a worker can claim the expired lease
and use `GET /v1/images/jobs/{id}` with the same payer. It never submits a
second edit. The worker uses the original source and selections for clipping.
The recovery window is 24 hours from dispatch, based on the result retention
documented by [GPTi2 Store](https://gpti2.store/). If no ID was saved, the
outcome can remain unknown and the user must confirm any new paid edit.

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
