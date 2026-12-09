# Image billing controls

These controls are deliberately independent of the request layer. The studio can
use them for generation, editing and batch forms without moving the submit
button or changing the account's existing navigation.

- Keep `ImageBillingSelection` in the caller's state (a personal source can be
  a draft without a key). Before a **new** submit, use
  `resolveImageBilling(selection, credentialsState, platformAvailable)`. Only
  send its `billing` when present. For a retry, use the original job payload and
  idempotency key according to the existing retry flow; do not re-resolve it
  against today's key list.
- Supply only owner-scoped key metadata to the components. Reset the selector
  state and invalidate cached or in-flight results on an account/session switch.
  Key `ImageCredentialsPanel` with that same account/session boundary using
  `accountScopeKey`. Keep the panel outside the studio form. When opening it
  through `onManageCredentials(provider, trigger)`, preserve the studio prompt.
- Pass an error mapped by the caller to safe, localized copy, not the body of a
  provider or vault response. Keep the selected source and prompt after an error;
  do not change the billing source to recover.
- `showGpti2Estimate(billing)` is a visibility guard, not a pricing API. Only
  render an estimate if the price is known for that specific GPTi2 source.
  Apply the same guard to option-level prices and the submit area. The selector
  does not render an estimate itself.
- Map the vault's add request to `NewImageCredential`; it carries the API key
  only once, on submission. Add/revoke callbacks update the owner's key
  metadata before settling. Pass reload callbacks for a failed list request.

Run `npm test -- src/features/image-billing` from the frontend. The isolated
tests do not cover the live studio route, mobile layout, dark mode, or backend
requests. Check those during integration, including keyboard focus, a revoked
key with another key available, and OpenAI/Gemini showing no GPTi2 estimate.
