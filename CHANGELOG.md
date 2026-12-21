# Changelog

## Unreleased

## v0.13.0 (2026-12-21)

### Changed
- **Behaviour change** `models.ScanResultData` now decodes its `any` fields (`QueryID`,
  `RecommendedVersion`) with `json.Number`: numeric wire values become `json.Number` instead of
  `float64`, so 64-bit SAST query IDs above 2^53 are no longer rounded. Callers that type-asserted
  `float64` must switch to `json.Number` (or use the new `ScanResultData.QueryIDString()`, which
  returns exact digits and reports `ok=false` for missing/non-integer/inexact IDs).
- `scans.Invoker`: `ForBranch` is now allowed in upload mode and is sent as the upload
  handler's `branch`, so uploaded scans are filed under that branch. `ForCommit`/`ForTag`
  remain mutually exclusive with upload.

### Added
- `workflows/scans.NewFindings` also returns the resolved findings (in the old scan, not
  the new) in `models.ScanComparison.ResolvedFindings`, ordered and capped per engine like
  `NewFindings` (`ResolvedTruncated` set on a cap hit; `Totals.Resolved` stays uncapped).
  An empty `oldScanID` now means "no baseline": only the new scan is fetched and all of its
  findings are new.
- `scans.PreRequestError` wraps every `Invoker.Start` failure that happens strictly before the
  scan-create request is sent (builder/config validation, presigned-URL request, archive PUT).
  If `errors.As` finds it, no scan was created, even when the transport retried the earlier
  requests; nothing returned after the create request is sent is ever wrapped. The concrete error
  type returned for these paths changes (it is now `*PreRequestError`), but `Unwrap` keeps
  `errors.As`/`errors.Is` on the original cause (e.g. `*ConfigurationError`) working.
- `Client.Scans().Cancel(ctx, scanID)` cancels a scan (PATCH `{"status":"Canceled"}`);
  idempotent: 404 (unknown) and 409 (already finished) return nil.
- `workflows/scans`: `LatestCompleted(ctx, *Backend, projectID, branch)` returns the
  newest Completed scan (nil, nil when none; never Running/Queued/Failed/Partial)
  and `NewFindings(ctx, *Backend, oldScanID, newScanID, perEngineCap, ...CompareOption)`
  returns findings new in the new scan, capped per engine. `models.ScanComparison`
  gains `NewFindings` and `Truncated` (set when any engine was capped; counts stay
  uncapped). Both are exposed as `Client.Scans().LatestCompleted` / `.NewFindings`.
- `workflows/projects`: `GetOrCreateForRepo(ctx, *Backend, name, CreateOpts)` and
  `Client.Projects().GetOrCreateForRepo` wrap `GetOrCreateByName` for a repo:
  `CreateOpts{RepoURL, Groups (group IDs), Tags, Origin}`. Concurrent in-process
  callers issue a single create. An existing project gets its `RepoURL` PATCHed
  if different and `Tags` merged (existing tags kept); no write when unchanged.
  Groups and origin apply only at creation.
- `workflows/policies`: `Evaluate(ctx, *Backend, scanID)` returns the policy
  evaluation result (`models.PolicyResponseModel`, including `BreakBuild`) for
  a scan. A scan with no policies assigned yields `BreakBuild == false`.
- `Client.Policies()` returns a `PoliciesHandle` with `Evaluate(ctx, scanID)`,
  making the workflow usable from outside the module.
- `scans.Invoker`: `WithBaseBranch(branch)` sets the SAST config `baseBranch`
  (PR target branch, for diff results; requires the SAST engine, else a
  `*cxerrors.ConfigurationError`) and `WithSourceOrigin(origin)` sets the
  request `sourceOrigin`. `models.SastConfig.BaseBranch` and
  `models.Scan.SourceOrigin` added.
- `Applications()` high-level handle: `GetByName(ctx, name)` finds an application by exact name
  (the server's `name` filter is a substring match; the SDK compares for equality) and returns
  `(nil, nil)` when none matches. `Projects(ctx, app)` resolves the application's projects as
  `ProjectRepoConfig` values, in the application's order, each with its primary branch
  (`MainBranch()`). Integrations that work per application no longer hand-build the lookup.

## v0.12.1 (2026-10-27)

### Fixed
- `GET /api/v1/credits/consumption` failed against the real service with
  `json: cannot unmarshal array into Go value of type json.Number`:
  `actionsPerformed` is an object holding an array
  (`{"actions":[{"actionType":"triage","transactionCount":4}],"total":4}`), not
  a map of counts. It is now the typed `models.CreditActionsPerformed`
  (`Actions []CreditActionCount`, `Total json.Number`), with
  `CreditActionCount{ActionType string; TransactionCount json.Number}`.
- The sub-object is informational, so it decodes tolerantly: any unexpected
  shape (null, `{}`, a string, the old map of numbers, a non-numeric total)
  leaves the zero value for that part and never fails the decode or loses
  `creditsUsed`. `creditsUsed` remains a decimal string.

### Changed (breaking)
- The type of `models.CreditConsumptionItem.ActionsPerformed` changed from
  `map[string]json.Number` to the struct `CreditActionsPerformed`. v0.12.0 was
  unusable against the real service and has a single known consumer, so the
  break is accepted in a patch release.

## v0.12.0 (2026-10-26)

### Added
- `Advanced().Credits()` with read access to two credits endpoints that
  Checkmarx does not document (shapes observed live):
  - `Consumption(ctx, models.CreditConsumptionQuery)` returns one typed page of
    `GET /api/v1/credits/consumption` (`models.CreditConsumptionPage`).
  - `ConsumptionAll(ctx, query)` walks every page (driven by `totalPages`) and
    returns all items; on any page error it returns `nil` and the error, never
    a partial list.
  - `ActionRates(ctx)` returns the raw JSON body of
    `GET /api/v1/credits/action-rates` (`json.RawMessage`, shape unconfirmed).
- `models.CreditConsumptionItem.CreditsUsed` is a decimal string and is never
  converted to a float. `ActionsPerformed` was `map[string]json.Number` (wrong, fixed in v0.12.1).
  Unknown response fields are ignored.

### Notes
- The paging query parameters are not confirmed. They default to `page` and
  `limit` (first page `1`) and can be overridden with
  `CreditConsumptionQuery.PageParam`, `LimitParam` and `FirstPage`.
  `ConsumptionAll` fails if a response's `currentPage` differs from the page
  requested, so a wrong guess cannot silently skip pages.

## v0.11.0 (2026-10-26)

### Added
- `models.AiConfig` (with `Config()`) builds the typed `ai` config entry. The
  scan Invoker accepts config type `ai`.
- `Invoker.WithFusion(model)` enables Checkmarx Fusion for the scan with the
  given LLM model. It appends `{"type":"ai","value":{"fusionEnabled":"true","llmModel":"<model>"}}`.
- Invoker rule: an `ai` entry with `fusionEnabled:"true"` requires `llmModel`.
  Without it the call returns a `ConfigurationError` before any HTTP call.
- `cxerrors.InvalidLLMError` (alias `cxone.InvalidLLMError`) is returned when
  CxOne answers `POST /api/scans` with HTTP 400 and error code 209.
- `ResponseError.ErrorCode` and `ResponseError.ServerMessage` are filled from
  the JSON error body (`code` and `message`).

### Notes
- The Fusion model is chosen only through the separate `ai` config entry, for
  example `{"type":"ai","value":{"fusionEnabled":"true","llmModel":"haiku-4.5"}}`.
  It is NOT chosen through `pansophiaEnabled` or `llmModel` on the `sast` entry.
- Known models today are `haiku-4.5` and `opus-4.7`. The SDK does not validate
  model names. CxOne rejects an unknown name with error code 209
  (`InvalidLLMError`).
- When no `ai` entry is sent, CxOne enables Fusion itself with its own default model.

## v0.10.1 (2026-10-23)

### Changed (breaking: import path)
- The module path is now `github.com/cx-andrew-gehring/cxone-sdk-golang`, the
  repository it is published from (it was `github.com/checkmarx-open-labs/cxone-sdk-golang`,
  which is not reachable). Update imports and `go get github.com/cx-andrew-gehring/cxone-sdk-golang@v0.10.1`;
  a `replace` directive is no longer needed. The API is unchanged from v0.10.0.
- `Version` is `0.10.1` (v0.10.0 still reported `0.9.0`, which also appeared in the
  `User-Agent`).
- The template project and its setup scripts use the new path and owner.

## v0.10.0 (2026-10-23)

Changes since `00d52c7`. v0.10.0 still declared the old module path; use v0.10.1.

### Fixed
- uploads: the presigned-URL PUT now sends `Authorization: Bearer <token>`
  when, and only when, the URL's origin (scheme + host + port) is exactly the
  client's API origin (tenants whose storage is fronted by the API host, e.g.
  `https://deu.ast.checkmarx.net/storage/uploads...`, answered 401 before).
  URLs on any other host (S3/MinIO) still get no Authorization header. The
  match is fail-closed (userinfo, trailing-dot or non-ASCII hosts, other
  ports/schemes never match). With the token attached, redirects are not
  followed (a 3xx surfaces as a `CommunicationError`), and a 401 triggers one
  token refresh and replay when the body is an `io.Seeker`. Used by
  `Advanced().Uploads().PutFile`/`UploadFromReader` and `ScanInvoker`
  upload mode.
- uploads: presigned upload URLs (signature query, userinfo) no longer appear
  in `CommunicationError` messages, fields or wrapped transport errors.
- projects: `GetOrCreateByName` looks the project up with the exact-match
  `names=` filter (previously `name=`, a substring match capped at 10 rows
  that could miss the project and cause a duplicate create).
- projects: when the create fails with a 4xx (lost a create race),
  `GetOrCreateByName` re-runs the exact-name lookup. For the measured
  duplicate-name rejection (HTTP 400, `code` 208, message `... already
  exists`; 409 is accepted too) it retries the lookup up to 3 times with a
  short ctx-aware backoff (0.5 s, 1 s, 2 s) and, if the project is still not
  visible, returns the new typed `*cxerrors.ConflictError` (alias
  `cxone.ConflictError`, wraps the original `*ResponseError`). Other 4xx get
  one re-lookup and then the original error, as before.
- aitriage: `CONFIRMED` (returned by the live service, not in the spec enum)
  is now a known terminal status: `Done()` is true and `Unknown()` false.

### Changed (behaviour / breaking)
- pagination: ALL iterators built on `pagination.Iterator` (every typed and
  raw `Iter*`, `Collect`, `ListAll`, `Results().Stream`/`StreamSAST`, and the
  high-level listings built on them) now stop on a page shorter than the
  requested page size and, where the endpoint reports it, once `totalCount`
  has been consumed (accounting for Pages vs Items offset mode). Previously
  they stopped only on an empty page, so a server that always returned a
  full page looped forever, and every walk ended with one extra empty-page
  request. Consequence: a service that caps the page size below the
  requested size ends the walk after its first page; use
  `Iterator.Total()` / `Results().StreamWithStats` to detect that.
- pagination: new safeguards on every iterator: `pagination.ErrPaginationStalled`
  (two identical consecutive pages, when the iterator has an identity key)
  and `pagination.Config.MaxPages` (default 100000,
  `pagination.ErrMaxPagesExceeded`).
- results: `/api/results` raw iterators default to page-count offsets and
  `/api/sast-results` to item-count offsets, per the OpenAPI specs (the
  typed `/api/results` iterator still advances by items).
- uploads: the presigned-URL PUT (`PutFile`, `PutFileAuth`, and the scan
  invoker without `WithUploadTimeout`) now always has a deadline:
  `httpClient.Timeout` when > 0, otherwise a two-hour ceiling (previously a
  client with `Timeout == 0` meant no limit). `PutFileWithTimeout` /
  `PutFileAuthWithTimeout` / `WithUploadTimeout(d)` set a different deadline,
  e.g. for very large archives. Deadline errors are `CommunicationError`s.
- scans: `ScanInvoker.WithTags` no longer sets `project.tags`; it sets the
  scan's own `tags`. Use the new `WithProjectTags` to set project tags (the
  API overwrites the project's existing tags). `ScanProject.Tags` is now
  `omitempty`, so `project.tags` is omitted from the scan request unless
  `WithProjectTags` is called.
- scans: the scan handler wire format omits an empty `repoUrl` and a zero
  `credentials` object (upload scans no longer send `"repoUrl":""` and empty
  credentials); `uploadFormat` is sent when set.
- scans: `WithEngines` validates names against the spec config-type enum
  (`sast`, `sca`, `kics`, `apisec`, `containers`, `microengines`, `aisc`);
  unknown or duplicate names return a `ConfigurationError` before any HTTP
  call. `scs` is accepted as a deprecated alias for `microengines`.
- scans: `WithConfigs` (raw `config[]` passthrough) satisfies the "at least
  one engine" requirement on its own; its types are validated like
  `WithEngines` and must not duplicate an engine already selected.

### Added
- `Scans().ListForProject(ctx, projectID)`;
  `Projects().Delete(ctx, id, cancelRunning)` (cancels Queued and Running
  scans first when asked, already-gone is success);
  `Projects().IterByNameRegex(pattern)`.
- AI triage: `Client.AITriage()` with `Submit` and `Result`
  (`workflows/aitriage.ResultInspector`: `Status`, `Done`, `Failed`,
  `Unknown`, `Detail`, `RawDetail`), `Advanced().AITriage()`, models
  `TriageRequest`, `TriageBucket`, `TriageAccepted`, `TriageResultEnvelope`
  (now with `RawDetail`), `TriageResultDetail`; typed `*cxerrors.TriageError`
  for 400/402/403. Note: `Detail()` is a typed projection: re-encoding it
  drops unknown fields and (`omitempty`) false/empty values; use
  `RawDetail()` for the body exactly as received.
- Risks: `Client.Risks().GroupIDs(ctx, projectID, engines...)`,
  `Advanced().Risks().ListRisks` / `IterRisks`.
- `WithProjectTags`, `WithUploadTimeout`, `WithConfigs` on the scan invoker;
  raw result iterators (`Advanced().Results().IterRaw` / `IterSASTRaw`),
  `Results().WithPagination`, `Results().Stream` / `StreamSAST`;
  `pagination.NewWithOptions`, `pagination.Options`, `pagination.OffsetMode`.
- `Iterator.Total()` (the server's totalCount as of the last page) and
  `Results().StreamWithStats` / `StreamSASTWithStats` returning
  `pagination.StreamStats{Delivered, Total, TotalKnown}` with `Truncated()`.
- `RetryAfter time.Duration` on `ResponseError` and `CommunicationError`:
  the parsed `Retry-After` header (seconds or HTTP-date) of the final
  response, 0 when absent. By default HTTP 429 is still NOT retried by the
  request funnel (CLAUDE.md §4.4); callers that retry use this value.
- `ClientBuilder.RetryOnTooManyRequests(maxWait time.Duration)`: an opt-in,
  OFF by default (default behaviour is unchanged: a 429 is returned at once
  with `RetryAfter`). With `maxWait > 0` the funnel retries a 429 within the
  existing `Retries` attempt budget, waiting the server's `Retry-After`
  (seconds or HTTP-date) or, when absent, the normal jittered backoff. The
  429 is returned unchanged instead when `Retry-After` exceeds `maxWait`,
  when it would outlast the call's deadline, or on the last attempt. Waits
  are cancelled with the context. Every method is retried, POST included:
  a 429 means the server did not process the request, so a re-send cannot
  duplicate its effect. Each retry emits the `request_retry` log event and
  `Metrics.IncRetry("status_429")`. Negative `maxWait` is a
  `ConfigurationError`. Documented in CLAUDE.md §4.4 as an optional extension.
- `Client.IsAPIOrigin(url)`: the same-origin rule the upload PUT uses for the
  bearer token, so callers can tell an API-origin upload failure from an
  object-store one.
- internal API: `uploads.PutFileAuth`, `uploads.PutFileAuthWithTimeout`,
  `uploads.Auth`, `uploads.SameOrigin`, `transport.Executor.Authenticator()`,
  `retry.ParseRetryAfter`, `retry.WithDelay`, `retry.UnknownOutcomeError`,
  `transport.Config.RateLimitMaxWait`. Existing signatures are unchanged.
