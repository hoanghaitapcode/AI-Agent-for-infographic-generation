# Manual test cases — Image generation workspace

## Scope

Validate the existing image-generation workspace and its two-card layout through the browser UI. The scope covers prompt editing, AI refinement, image generation, preview, download, confirmation before applying, reload persistence, error recovery, session safety, locale/theme, and responsive layout.

The scope excludes canvas/editor editing, layer manipulation, live provider quality, PostgreSQL data integrity, and performance benchmarking. Use a test environment with a deterministic image-generation fixture or provider response.

## Preconditions

1. Open the application in a supported browser.
2. Sign in with a test account.
3. Open an existing project and artifact, or create one with permission to generate an image.
4. Confirm the artifact generation page shows the prompt card and illustration preview card.
5. Prepare one prompt: `An illustrated coastal town at sunset`.

## Test cases

| ID | Test | Steps | Expected result |
| --- | --- | --- | --- |
| IMG-M01 | Open generation workspace | Open an artifact generation route. | The page loads without console, hydration, or translation errors. The prompt and preview cards are visible. |
| IMG-M02 | Edit prompt | Enter the prepared prompt. Refresh only after the save indicator completes. | The prompt remains unchanged after refresh. The character counter updates and accepts text up to the documented limit. |
| IMG-M03 | Refine and undo | Enter a prompt, select `Refine with AI`, then select `Undo refinement`. | A refined prompt appears. Undo restores the exact original prompt. No image is generated automatically. |
| IMG-M04 | Generate one image | Enter a valid prompt and select `Generate illustration`. | The button enters a loading state, duplicate submission is prevented, and the result eventually appears in the preview card. |
| IMG-M05 | Preview and provider state | Wait for the generated result. Inspect the result status and provider notice when the environment is configured for mock mode. | The result is shown as an authenticated image preview. Mock mode is labelled only when the response explicitly reports mock mode. |
| IMG-M06 | Download image | Select `Download` on a successful result. | The browser downloads a PNG or JPEG with an `infocraft-<asset-id>` filename. No navigation occurs. |
| IMG-M07 | Cancel apply confirmation | Select `Apply to document`, then `Cancel`. | The confirmation closes. The preview and prompt remain. The document is unchanged. |
| IMG-M08 | Confirm apply and reload | Select `Apply to document`, then `Apply and save`. Reload the artifact. | The image is applied once, the result shows applied state, and reload does not create a second generation request or second document commit. |
| IMG-M09 | Apply conflict | Arrange for the document revision to change before confirming apply, then confirm. | An actionable conflict error appears inside the confirmation dialog. The prompt and generated preview remain. No automatic retry or duplicate apply occurs. |
| IMG-M10 | Job status recovery | Make the first job-status request return an unavailable response, then select `Check status`. | The UI shows an interrupted status and recovery action. Recovery performs a GET for the known job only; it does not enqueue another image. |
| IMG-M11 | Session expiry during generation | Start generation, expire or log out the session before the job response returns. | The late response is ignored. The stale result cannot be applied. The entered prompt is retained and a login action is available. |
| IMG-M12 | Locale and theme | Repeat the empty and successful-result states in Vietnamese and English, and in light and dark themes. | Labels, status text, errors, and buttons are translated. Theme tokens remain readable and no layout shifts or console errors occur. |
| IMG-M13 | Responsive layout | Check widths 390px, 768px, 1440px, and 1920px. | At mobile widths the cards stack vertically. At desktop widths they sit side by side. There is no horizontal page overflow and all controls remain reachable. |
| IMG-M14 | Keyboard access | Navigate with Tab and activate prompt, refine, generate, download, cancel, and confirm controls using the keyboard. | Focus is visible, order is logical, buttons have accessible names, and the confirmation dialog traps focus until closed. |

## Evidence to record

For each failed case, record the case ID, account/environment, route, viewport, locale, theme, exact steps, expected result, actual result, screenshot or screen recording, and browser console/network error if present. Never include credentials or access tokens.

## Pass criteria

The manual run passes when all applicable cases pass, no generated image can be applied after session expiry, no duplicate generation or apply request is observed, and the layout remains usable at the four required viewport widths.
