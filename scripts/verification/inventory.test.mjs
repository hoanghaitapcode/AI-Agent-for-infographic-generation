import { test } from "node:test";
import assert from "node:assert/strict";
import { spawnSync } from "node:child_process";
import { fileURLToPath } from "node:url";

const cli = fileURLToPath(new URL("./go-inventory.mjs", import.meta.url));
const event = (Test, Action, Package = "infocraft.local/api/internal/integration") => ({ Package, Test, Action });
// Independent transcript inventory for the required PostgreSQL cases.
const dbCases = [
  ["auth", "TestAuthPostgreSQLFlow"], ["auth", "TestR06_T08_PostgreSQLIntegration"],
  ["auth", "TestGoogleIdentityRequiresPasswordToLinkExistingAccount"],
  ["auth", "TestGoogleRecoveryPreservesLegacyAccountAndProject"],
  ["projects", "TestProjectAPIIntegration"], ["projects", "TestProjectCreationRollbackIntegration"],
  ["artifacts", "TestArtifactAPIIntegration"], ["artifacts", "TestCreateRollbackIntegration"], ["artifacts", "TestMigrationIntegration"],
  ["artifacts", "TestImagePromptMigration"],
  ["editing", "TestDocumentSaveIntegration"], ["editing", "TestArtifactDocumentIsolationIntegration"],
  ["editing", "TestEditOperationsIntegration"], ["editing", "TestEditProposalsIntegration"],
  ["images", "TestArtifactGenerationDatabaseIntegration"], ["images", "TestR02_T08_PostgreSQLTwoModuleInstances"],
  ["images", "TestR03_T09_PostgreSQLTwoInstancesUniqueAndCAS"],
  ["images", "TestR04_PostgreSQL_Integration"],
  ["images", "TestBYOKPostgresDurableSelectionAndRevokedReplay"],
  ["promptpipeline", "TestIntegrationDesignCacheScopeConcurrencyAndExpiry"],
  ["images", "TestIntegrationStudioDesignSuggestAndPrivateGenerate"],
  ["images", "TestIntegrationPreviewBeforeApproval"],
  ["images/credentials", "TestPostgresVaultOwnerScopeAndRevocation"],
  ["images", "TestImageVersionsBackfillIntegration"], ["images", "TestImageVersionsDatabaseIntegration"],
  ["versions", "TestVersionAPIIntegration"], ["platform/httpserver", "TestMCPPostgreSQLIntegration"], ["integration", "TestIntegrationWeek2CrossTrackAcceptance"],
  ["planning", "TestIntegrationPlanningRecoversExpiredLeases"],
  ["planning", "TestIntegrationContentDraftMigration"],
  ["planning", "TestIntegrationContentDraftLifecycle"],
  ["planning", "TestIntegrationContentDraftRecovery"],
  ["planning", "TestIntegrationDirectionsLifecycleAndOwnership"],
  ["planning", "TestIntegrationDirectionsRejectStaleLineage"],
  ["planning", "TestIntegrationOutlineLifecycleAndWorker"],
  ["planning", "TestS4_06_T01_EditAndSaveDraft"],
  ["planning", "TestS4_06_T02_ReorderPagesAndSections"],
  ["planning", "TestS4_06_T03_DeleteRequiredSection_DraftSaves_ApproveBlocked"],
  ["planning", "TestS4_06_T04_UserOriginAndFakeEvidence"],
  ["planning", "TestS4_06_T05_ApproveValidDraft_Idempotent"],
  ["planning", "TestS4_06_T06_EditAfterApprovalClearsActiveApproval"],
  ["planning", "TestS4_06_T07_VersionConflict"],
  ["planning", "TestS4_06_T08_InvalidParentOutline"],
  ["planning", "TestS4_06_T09_FakeHashAndForeignProject"],
  ["planning", "TestIntegrationBatchGeneratesAndAppliesApprovedPages"],
  ["planning", "TestIntegrationBatchStartIsAtomicAndIdempotent"],
  ["planning", "TestIntegrationBatchBYOK"],
  ["planning", "TestStylePersonalBatch"],
  ["planning", "TestStyleBatch82"],
  ["planning", "TestIntegrationBatchRecoversRetriesAndAbandons"],
  ["planning", "TestIntegrationBatchCoordinatorAdvancesPastUnknownBatches"],
  ["planning", "TestIntegrationBatchApplyConflictsAndOwnership"],
  ["billing", "TestAwaitingCostRecovery"],
  ["billing", "TestMissingPricePause"],
  ["billing", "TestPaymentOrderIdempotent"],
  ["billing", "TestPaymentNotificationConflictAndAuthority"],
  ["billing", "TestPaymentExpiryAndPendingGateway/true"],
  ["billing", "TestPaymentExpiryAndPendingGateway/false"],
  ["billing", "TestPaymentRecoveryAndReversal/without_IPN"],
  ["billing", "TestPaymentRecoveryAndReversal/delayed_gateway"],
  ["billing", "TestPaymentRecoveryAndReversal/late_capture"],
  ["billing", "TestPaymentRecoveryAndReversal/void_before_commit"],
  ["billing", "TestPaymentLostLeaseAndRestart"],
  ["billing", "TestQRWebhookSchedulesOnlyVerifiedMoney/verified"],
  ["billing", "TestQRWebhookSchedulesOnlyVerifiedMoney/wrong_amount"],
  ["billing", "TestQRWebhookSchedulesOnlyVerifiedMoney/signed_notification_with_empty_code"],
  ["billing", "TestQRManualCheckRespectsOwnershipAndCooldown"],
  ["billing", "TestVietQROrderKeepsOriginalDestination"],
  ["billing", "TestQRRecoveryWithoutWebhook"],
  ["billing", "TestQRPaymentStream"],
  ["billing", "TestQRWebhookAfterExpiry"],
  ["billing", "TestQRWebhookDuringLookup"],
  ["billing", "TestQRFirstWebhookPreservesBackoff"],
  ["billing", "TestQRVerificationDeadline"],
  ["billing", "TestQRDelayedSettlement"],
  ["billing", "TestWalletAndQuoteEndpoints"],
  ["billing", "TestConcurrentHoldsAndCappedSettlement"],
  ["projects", "TestIntegrationDeletePendingPayment"],
  ["planning", "TestIntegrationPersonalBatchWithSpendingDisabled"],
  ["planning", "TestIntegrationActiveBatchProtectsSourceAndOutputs"],
  ["planning", "TestIntegrationBatchQuote"],
  ["platform/httpserver", "TestWalletRoutes"],
  ["images", "TestIntegrationPaidImages"],
];
const healthy = () => dbCases.flatMap(([pkg, name]) => [event(name, "run", `infocraft.local/api/internal/${pkg}`), event(name, "pass", `infocraft.local/api/internal/${pkg}`)]);
function inventory(events, args = []) {
  const result = spawnSync(process.execPath, [cli, ...args], { input: events.map(value => JSON.stringify(value)).join("\n"), encoding: "utf8" });
  return { ...result, report: result.stdout ? JSON.parse(result.stdout) : undefined };
}

test("R03 PostgreSQL coverage is required rather than silently omitted", () => {
  const result = inventory(healthy().filter(value => value.Test !== "TestR03_T09_PostgreSQLTwoInstancesUniqueAndCAS"));
  assert.equal(result.status, 1);
  assert.equal(result.report.required.not_run, 1);
  assert.ok(result.report.tests.some(value => value.test === "TestR03_T09_PostgreSQLTwoInstancesUniqueAndCAS" && value.status === "not_run"));
});

test("R04 PostgreSQL coverage is required rather than silently omitted", () => {
  const result = inventory(healthy().filter(value => value.Test !== "TestR04_PostgreSQL_Integration"));
  assert.equal(result.status, 1);
  assert.equal(result.report.required.not_run, 1);
  assert.ok(result.report.tests.some(value => value.test === "TestR04_PostgreSQL_Integration" && value.status === "not_run"));
});

test("the Studio preview must run with PostgreSQL", () => {
  const preview = "TestIntegrationPreviewBeforeApproval";
  const missing = inventory(healthy().filter(value => value.Test !== preview));
  assert.equal(missing.status, 1);
  assert.equal(missing.report.required.not_run, 1);
  assert.ok(missing.report.tests.some(value => value.test === preview && value.status === "not_run"));
});

test("required DB mode rejects skipped image version tests", () => {
  const imageVersionTests = ["TestImageVersionsBackfillIntegration", "TestImageVersionsDatabaseIntegration"];
  const result = inventory(healthy().map(value => value.Action === "pass" && imageVersionTests.includes(value.Test)
    ? { ...value, Action: "skip" }
    : value));
  assert.equal(result.status, 1);
  assert.deepEqual(result.report.tests.filter(value => value.status === "skip").map(value => value.test), imageVersionTests);
});

test("R14-T06: the old prefix-selected test cannot stand in for all required DB tests", () => {
  const result = inventory([
    event("TestIntegrationWeek2CrossTrackAcceptance", "run"),
    event("TestIntegrationWeek2CrossTrackAcceptance", "pass"),
  ]);
  assert.equal(result.status, 1);
  assert.equal(result.report?.status, "fail");
  assert.equal(result.report.required.pass, 1);
  assert.equal(result.report.required.not_run, dbCases.length - 1);
  assert.ok(result.report.tests.some(value => value.test === "TestArtifactAPIIntegration" && value.status === "not_run"));
});

test("required DB subtest skips cannot be hidden by a passing parent", () => {
  const result = inventory([...healthy(),
    event("TestAuthPostgreSQLFlow/Login", "run", "infocraft.local/api/internal/auth"),
    event("TestAuthPostgreSQLFlow/Login", "skip", "infocraft.local/api/internal/auth"),
  ]);
  assert.equal(result.status, 1);
  assert.equal(result.report.status, "fail");
  assert.equal(result.report.unexpected_skips.length, 1);
});

test("a package/build failure outside required DB tests still fails the lane", () => {
  const result = inventory([...healthy(), { Package: "infocraft.local/api/cmd/api", Action: "fail" }]);
  assert.equal(result.status, 1);
  assert.equal(result.report.status, "fail");
});

test("healthy required inventory passes while the optional Go browser skip remains separate", () => {
  const result = inventory([...healthy(), event("TestEditorBrowserIntegration", "run"), event("TestEditorBrowserIntegration", "skip")]);
  assert.equal(result.status, 0);
  assert.equal(result.report.status, "pass");
  assert.deepEqual(result.report.required, { executed: dbCases.length, pass: dbCases.length, fail: 0, skip: 0, not_run: 0 });
  assert.equal(result.report.all.skip, 1);
  assert.equal(result.report.optional[0].status, "skip");
});

test("R14-T05: absent DB explicitly reports not_run, never a DB pass", () => {
  const result = inventory([], ["--database", "absent", "--commit", "fixture-commit"]);
  assert.equal(result.status, 0);
  assert.equal(result.report.status, "not_run");
  assert.equal(result.report.reason, "TEST_DATABASE_URL_absent");
  assert.equal(result.report.required.not_run, dbCases.length);
  assert.equal(result.report.required.pass, 0);
  assert.equal(result.report.commit, "fixture-commit");
});

test("nonzero Go exit cannot be overridden by a complete passing transcript", () => {
  const result = inventory(healthy(), ["--go-exit", "1"]);
  assert.equal(result.status, 1);
  assert.equal(result.report.status, "fail");
});

test("an unfinished test makes a truncated otherwise-green transcript fail", () => {
  const result = inventory([...healthy(), event("TestInterrupted", "run")]);
  assert.equal(result.status, 1);
  assert.equal(result.report.all.not_run, 1);
});

test("malformed Go JSON fails without echoing raw log contents", () => {
  const result = inventory([...healthy(), "raw-log-secret-sentinel"]);
  assert.equal(result.status, 1);
  assert.equal(result.report.invalid_input, true);
  assert.doesNotMatch(result.stdout + result.stderr, /raw-log-secret-sentinel/);
});

test("absent-DB mode accepts explicit DB skips from a fast-lane transcript, not a DB pass", () => {
  const skipped = dbCases.flatMap(([pkg, name]) => [event(name, "run", `infocraft.local/api/internal/${pkg}`), event(name, "skip", `infocraft.local/api/internal/${pkg}`)]);
  const result = inventory([...skipped, event("TestUnit", "run"), event("TestUnit", "pass")], ["--database", "absent"]);
  assert.equal(result.status, 0);
  assert.equal(result.report.status, "not_run");
  assert.equal(result.report.required.skip, dbCases.length);
  assert.equal(result.report.required.pass, 0);
  assert.equal(result.report.all.pass, 1);
});

test("an outline test returning early with a pass must fail the absent-DB lane", () => {
  const draft = healthy().filter(value => value.Test === "TestS4_06_T01_EditAndSaveDraft");
  const result = inventory(draft, ["--database", "absent"]);
  assert.equal(result.status, 1);
  assert.equal(result.report.required.pass, 1);
});

test("absent or unknown DB mode cannot relabel a passing DB transcript", () => {
  for (const mode of ["absent", "unknown"]) {
    const result = inventory(healthy(), ["--database", mode]);
    assert.equal(result.status, 1);
    assert.equal(result.report.status, "fail");
  }
});
