# BYOK image provider transports

This leaf package does not wire routes, job persistence, or credential storage.
Resolve and check the caller's key in the worker before passing it to an
adapter. Never place the raw key in a job, idempotency fingerprint, or log.

| Provider | API | Image options |
| --- | --- | --- |
| OpenAI GPT Image | [Image generation](https://developers.openai.com/api/reference/resources/images/methods/generate), [multipart edits](https://developers.openai.com/api/reference/resources/images/methods/edit) | `Size` (pixels or auto), `Quality` (low, medium, high, auto) |
| Gemini image-capable model | [Gemini Interactions image generation and editing](https://aistudio.google.com/docs/image-generation), API revision 2026-05-20 | `AspectRatio` (ratio), `ImageSize` (provider resolution tier; verify against configured model) |

Both adapters require an explicitly selected deployment model. Verify that
model's support and options before exposing it in UI. Do not build provider
base URLs from user input. Leave them empty to use the official HTTPS hosts.
The Gemini adapter accepts one stateless, synchronous interaction per operation;
it does not resume server-side interactions. Neither adapter implements GPTi2.

Both operations preserve the prompt and edit source. Input and output are
limited to validated PNG/JPEG headers, 12 MiB per image, and 64 million pixels;
the bounded response envelope is 20 MiB. OpenAI requests inline output and
forces PNG. Gemini reads the first image block in a completed model output.

On `provider_outcome_unknown`, do not silently retry or switch provider:
dispatch may have been charged. Successful HTTP responses without valid image
bytes are also not a reason to replay automatically. The adapters never follow
redirects, fetch returned URLs, or attach raw upstream errors.

Local tests: `cd backend && go test -race ./internal/images/byokprovider`.
All requests in this package's tests use fake keys and local/injected transports.
Real provider/model behavior still needs a staging check.
