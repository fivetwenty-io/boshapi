# Changelog

All notable changes to this project will be documented in this file.

The format is based on [Keep a Changelog](https://keepachangelog.com/en/1.0.0/),
and this project adheres to [Semantic Versioning](https://semver.org/spec/v2.0.0.html).

The minor version number tracks the BOSH Director API version; the patch version is boshapi's own. A patch release may include breaking API changes while the module version is 0.x.

## [Unreleased]

## [0.284.1] - 2026-12-24

### Added

- `DeployOptions.Context` pins a deploy to the cloud and runtime configs that a diff was made against.

- `CreateConfigRequest.ExpectedLatestID` guards a config write. When the newest version the director holds has a different ID, `Configs().Create` returns a `*ConfigConflictError` that carries the newest ID, and nothing is stored.

- `DeleteDeploymentOptions.KeepSnapshots`, `DeploymentListOptions.ExcludeLock`, `LinkConsumer.Optional`, and `LinkConsumer.LinkConsumerDefinition` expose more of what the director accepts and returns. The last one has the new type `LinkConsumerDefinition`.

- `boshapi.ErrInvalidDirectorURL` is returned when a client is built with a `DirectorURL` that the client cannot use whole.

- `AuthError.ContextErr` holds the caller's context error when the caller's context had ended by the time authentication failed, and it is nil otherwise.

- `EventNotFoundError` is returned for a missing event, and the new sentinels `ErrEventIDInvalid`, `ErrScanAndFixInstancesRequired`, `ErrLinkRequestRequired`, `ErrLinkAddressOptionsRequired`, `ErrSSHRequestRequired`, `ErrNewStateRequired`, and `ErrTaskStateMissing` name the new refusals.

### Changed

- A `DirectorURL` with a path, a query, or a fragment is now refused with `ErrInvalidDirectorURL`, and so is one that cannot be parsed, names no host, or has a scheme other than `http` or `https`. The client used to drop a path, a query, or a fragment without a word and send its requests to the root of the host. A single trailing slash is still accepted, but `https://host//` counts as a URL with a path.

- A config that sets only one half of a pair, such as `ClientID` without `ClientSecret`, is now refused with `ErrInvalidAuthConfig`. The client used to ignore the half it was given, so requests could go out with no credentials at all. A half that comes after a complete method in the order of use is still ignored.

- Discovery now fails when a director reached over `https` names a UAA at an `http` URL, because the token request would send the client secret unencrypted. To use that UAA anyway, set `TokenURL` and leave `Auth` at `AuthFromConfig`.

- Calls that wait while another call authenticates now share its failure, where each of them used to send a request of its own. A waiting call still tries for itself when the other call's context had ended, or when the other call ran without retries and the waiting one allows them. A later call always tries again.

- `HTTPTimeout` now also limits how long the answer to an upload and the error answer to a download may take to arrive once their headers have. A director that stalled halfway through one used to hold the call until its context ended.

- `CloudCheck().ScanAndFix` now refuses a nil request, a request with no jobs, and a job with no instances. The director reported these as a completed fix that had checked nothing.

- `Instances().UpdateState` now refuses nil options or an empty `NewState` before it sends anything.

- `Events().Get` now refuses an ID that is not a decimal integer, and it returns `*EventNotFoundError` for a missing event.

- `Configs().DeleteByTypeAndName` now returns `*ConfigNotFoundError` when the director holds no config with that type and name.

- `InstanceNotFoundError` and `ReleaseJobNotFoundError` now unwrap to the director's `*APIError`.

- `PollUntilComplete` now stops with `ErrTaskStateMissing` when a task check answers without a state.

- The errors for a lost answer now promise a lookup by context ID only for deploys, deployment deletes, instance state changes, and errand runs, which are the calls whose task records the ID.

- `ParseSSHResults` has new error text for empty output, and it now refuses `null`, which it used to accept as an empty list of results.

- The errors from `ParseVMDetails` and `ParseErrandResults` for an object that cannot be decoded now read "decoding the object: " in front of the cause. The rest of each error is unchanged.

- The path segment errors from the per-instance actions and the SSH calls now name the public method.

- The documentation now says what the director really does in several cases. An empty `States` in `CancelTasksRequest` cancels queued tasks only. A `TaskListOptions.Verbose` below 2 hides many task types. `Events().List` returns at most 200 events. The cloud config diff is never redacted. In `ConfigListOptions`, a positive `Limit` wins over `Latest`.

### Deprecated

- The `Instance` fields `VMType`, `DiskCIDs`, `State`, `Bootstrap`, `Ignore`, `Processes`, and `Vitals` are deprecated, because `Instances().List` never sets them. Read them from `VMDetails` with `Instances().ListDetailed` and `ParseVMDetails`.

- `PackageMatch`, `QueryParams`, `NewQueryParams`, `InstanceDetail`, `Expects`, and `ParseAPIError` are deprecated, because no client method uses them.

### Fixed

- `MaxResponseBytes` no longer cuts error answers. A small cap could remove the director's error code, which made a missing deployment look like a missing route and a scope denial look like an expired token.

- An error or redirect answer whose body breaks off now keeps its status, so a deploy whose redirect arrived still returns its task, and a request the director refused is no longer reported as having an unknown outcome. This also holds when the caller's context ends while the body of an error answer is being read, and the call then returns an `*APIError`.

- An upload whose reader fails after it has handed over its last byte now reports an unknown outcome, because the director may already have the whole body.

- An `AuthError` caused by the client's own timeout no longer says that the caller's context ended. It points at the server that did not answer and at `HTTPTimeout`.

- A call whose context was canceled with a cause now matches `context.Canceled` as well as the cause.

- A `DirectorURL` with an uppercase scheme, such as `HTTPS://`, now works.

- A failed call no longer closes the idle connections of the transport in `Config.HTTPClient`.

- A response body that fails to close is now reported to the configured `Logger` instead of being printed to standard error.

- `Links().GetAddress`, `Links().Create`, `SSHClient().Setup`, and `SSHClient().Cleanup` now refuse a nil argument before they send anything.

- `Instances().Stop`, `Start`, `Restart`, and `Recreate` no longer write to the caller's options.

- `make tag` now refuses to run without a `VERSION` of the form `vX.Y.Z`. It used to create a tag named after the branch and commit.

### Security

- Credentials in `DirectorURL` no longer appear in any error or log line. They are still sent as HTTP Basic on each request to the director that has no other credentials.

- The debug log now hides the `Set-Cookie` header, and it hides the request's credentials when a response header repeats them.

## [0.284.0] - 2026-12-24

### Changed

- boshapi now tracks BOSH Director v284.0.3, the latest release, and the README says so. The director's REST API is the same in v284.0.3 as it was in v283.1.8, because no controller, route, or model changed between them. The library's types and calls therefore stay as they were, and a program built on v0.283.12 works unchanged against a v284 director. The director's new major version comes from rewriting bosh-nats-sync in Go, and no caller of the API sees that change.

- One director change alters the result of a call the library already makes. The `delete_vm` resolution for an unresponsive agent, which `CloudCheck().ResolveProblems` can apply, now also removes the instance's DNS records.

## [0.283.12] - 2026-12-24

### Changed

- Raised the Go floor to `go 1.27.5`, the latest Go release, and the README now says "Requires Go 1.27.5 or later."

## [0.283.11] - 2026-12-14

### Added

- `Config.HTTPClient` supplies the `*http.Client` that sends every request, so a caller can bring a transport of its own, such as one that dials through a tunnel or a proxy, or one that trusts a CA pool the caller manages. The director's API calls, the `GET /info` that discovers UAA, and the token requests to UAA all go through it. The library works on copies of the client and never changes the one it was given. It takes the client's `Transport`, `Jar`, and `Timeout`, and `HTTPTimeout` applies only when the client's own `Timeout` is zero. A download still has no whole-request timeout, and the client never follows a redirect, whatever its `CheckRedirect` says. The client carries its own TLS settings, so a config that sets `HTTPClient` together with `CACert` or `SkipTLSVerify` fails with the new `ErrInvalidHTTPConfig`, because those fields would be ignored. A GET that makes the director start a task, such as `VMs().ListDetailed`, is sent through a copy of the transport that opens a fresh connection, so the transport must be an `*http.Transport`, or nil for the default. With any other transport such a GET fails before it is sent, and every other call works.

- `Config.MaxResponseBytes` caps the body of every success answer that the client reads, so a director, or a proxy in front of it, that answers with far more than expected cannot fill the caller's memory. A body over the cap returns the new `*ResponseTooLargeError`, which names the method, path, status, limit, and the Content-Length the director announced, or -1 when it announced none, and it never repeats the body. A Content-Length over the cap fails before a byte is read, and a body of unknown length is read one byte past the cap and refused. The request is never retried, and `IsOutcomeUnknown` is false for the error, because the director answered with a success and the request took effect. The cap covers the API calls, the `GET /info` that discovers UAA, and the downloads that return a stream, which hand out `MaxResponseBytes` bytes and then fail with the same error from `Read`. An error answer is not capped by it and stays an `*APIError`. Zero, the default, means no cap, and a negative value fails with `ErrInvalidHTTPConfig`.

- `Tasks().GetOutputRange` reads bytes `from` through `to`, both inclusive, of a task's output with `GET /tasks/<id>/output` and a `Range` header, so a caller can page through a long log. It returns a `*TaskOutputRange` whose `Data` holds the bytes, `From` the offset where they begin, `Total` the whole size of the output taken from `Content-Range`, and `Honored` whether the director read the range. The director ignores the range for some output and answers 200 with the whole of it, and then `Honored` is false, `From` is zero, and `Data` is the whole output for the caller to cut. A 204 for a task with no output is the same, with a total of zero. A range that starts past the end, which the director answers with a 416 and `Content-Range: bytes */<total>`, is not an error. It returns an empty `Data` with `Honored` true and the total, so a pager can tell it has reached the end. A `Total` of -1 means the director answered a range with `bytes first-last/*`. A negative `from`, or a `to` below `from`, returns the new `ErrOutputRangeInvalid` before anything is sent. A 206 whose `Content-Range` is missing, cannot be read, starts at a byte other than the one asked for, or disagrees with the length of the body returns the new `ErrContentRangeInvalid`, because the offset of those bytes cannot be trusted. The director does not align a range to whole lines, so a caller that wants lines cuts them itself. With `MaxResponseBytes` set, an ignored range that sends a whole output over the cap returns a `*ResponseTooLargeError`. `TasksClient` gains this method, so a hand-written fake of the interface needs it too.

## [0.283.10] - 2026-11-11

### Changed

- Raised the Go floor to `go 1.27.4`, the latest Go release, and the README now says "Requires Go 1.27.4 or later."

- Bumped the indirect `go.yaml.in/yaml/v3` from v3.0.5 to v3.0.6. Only `testify` pulls it in, so it reaches the tests and not the library.

## [0.283.9] - 2026-10-16

### Fixed

- A task-creating mutation that the director answers with a 303 to `/tasks/<id>` now returns its task, as a 302 does. Before, it failed as an unknown outcome. A director sends a 303 for every request other than a GET over HTTP/1.1, so calls such as `POST /deployments` and `PUT /deployments/<d>/jobs/*` failed against a real director even though it had started the task. A 301, 307, 308, or any other redirect is still refused, and the `*RedirectError` for one now names the refused status, where it used to claim that Location held no task ID.

## [0.283.8] - 2026-10-11

### Added

- `Stemcells().UploadFile` uploads a stemcell tarball from an `io.Reader` with `POST /stemcells`, the way `bosh upload-stemcell` sends a local file. It sends the raw tarball as `application/x-compressed` with the size from `UploadStemcellFileOptions.Size` as the Content-Length, and `Fix` goes in the query. It follows the rules of `Releases().UploadFile`, so the body streams from the reader and is never held in memory, which matters for a stemcell of several gigabytes, the context ends the upload even while a `Read` on the reader blocks, a request that ends before the whole body is sent waits for a `Read` in progress to return or for the context to end, and the upload is sent at most once. A missing reader or a size that is not above zero returns `ErrUploadFileInvalid` before anything is sent.

- `Releases().UploadFile` uploads a release tarball from an `io.Reader` with `POST /releases`, the way `bosh upload-release` sends a local file. It sends the raw tarball as `application/x-compressed` with the size from `UploadReleaseFileOptions.Size` as the Content-Length, and `Rebase` and `Fix` go in the query. Exactly `Size` bytes are read from the reader and sent, so a longer reader still gets its task, and a reader that ends or fails before `Size` bytes fails the upload before the director has all of it. That error is a `*TransportError` with `BodyCutShort` set, whose message says the upload was cut short and the director cannot have accepted it, so `IsOutcomeUnknown` is false for it, and it wraps `io.ErrUnexpectedEOF` or the reader's own error, so `errors.Is` finds it. The body streams from the reader and is never held in memory, `HTTPTimeout` bounds only the wait for the director's answer after the last byte, and the context bounds the upload, even while a `Read` on the reader blocks. When the call returns, nothing reads the reader any more, except a `Read` that was already blocked when the context ended, and no further `Read` follows that one. When the request ends before the whole body is sent, because the director answers early, as its nginx does with a 413, or because the connection drops with no answer, the call stops sending and waits for a `Read` in progress to return before it returns, so a reader that blocks at that moment holds the call until the `Read` returns or the context ends. Give the context a deadline when the reader can stall. A stream cannot be replayed, so the upload is sent at most once. It is never retried, and a 401 is never resent, but the rejected token is replaced, so a caller who sends the upload again carries a new token. A missing reader or a size that is not above zero returns `ErrUploadFileInvalid` before anything is sent.

- `Instances().Get` reads one instance with `GET /deployments/<deployment>/jobs/<job>/<index_or_id>`, escapes each path segment, and decodes the short record the director answers with into an `InstanceSummary`, which holds the deployment, job, index, ID, state, and persistent disk CIDs. A 404 with code 70001, which is the new constant `ErrorCodeInstanceNotFound`, returns an `*InstanceNotFoundError`, and a missing deployment stays an `*APIError`.

- `Deployments().CertificateExpiry` reads `GET /deployments/<deployment>/certificate_expiry` and escapes the name in the path. It returns a `DeploymentCertificateExpiry` for each certificate variable from the deployment's last successful deploy, with the variable's name and ID, the expiry date, and the days left, which is negative once the certificate has expired.

- `Tasks().CancelMatching` cancels every task that a `CancelTasksRequest` selects with `POST /tasks/cancel`. The request holds the states, the types, and the deployment to match, and a nil request, or one that sets none of the three, returns `ErrCancelSelectorRequired` before anything is sent, because the director reads an empty selector as every queued task of every deployment. A caller who wants that passes `States: []string{"queued"}`. The director answers 204 without a count, and `CancelMatching` returns a `*RedirectError` for any 3xx answer, as `Tasks().Cancel` does.

- `Packages().DownloadBlob` streams a package or compiled package archive with `GET /packages/blobs/<id>` and escapes the blobstore ID in the path. It follows the rules of `Resources().Download`, so the body is never held in memory and `HTTPTimeout` bounds only the wait for the headers. An unknown ID returns an `*APIError` with status 400, and an empty ID or one made of dots returns an error before anything is sent.

- `Releases().GetJob` reads one release job, with its spec, from `GET /jobs`, which matches the job by release name, job name, and fingerprint. It unwraps the one-element list the director answers with into a `ReleaseJobDetail`, whose `Spec` is the parsed job spec. A 404 returns a `*ReleaseJobNotFoundError`, and an empty argument returns `ErrJobSelectorRequired` before anything is sent.

- `ErrorCodeUnauthorizedToAccessDeployment` is 600000, the code the director attaches to a 401 when a valid token lacks the scope a route needs.

- `Problem.InstanceGroup` holds the instance group a problem belongs to, which the director lists as `instance_group`. It is the key `ResolveProblemsRequest.MaxInFlightOverrides` uses, and it is empty for a problem that belongs to no group.

- `Instance.ExpectsVM` holds the director's `expects_vm` for each instance of the listing, so a caller can tell an instance that expects no VM from one whose VM is missing. Only `Instances().List` sets it, because only `GET /deployments/{deployment}/instances` sends `expects_vm`, so it reads false in an `InstanceDetail` and when the director is too old to send it.

- `ErrExportRequestRequired` is returned by `Releases().ExportRelease` for a nil request, before anything is sent. Before, a nil request went out as the JSON `null` and the director failed on it.

- `ErrPathSegmentInvalid` is returned, before anything is sent, when a name or ID that goes into a request path is empty, `.`, or `..`.

### Breaking

- `ErrandResult.ExitCode` is now an `*int`. A nil value means the director reported no exit code, because the `exit_code` key was missing or null, and callers must stop reading 0 as success when the code is missing. Before, it was an `int`, so a missing or null code decoded as 0, which looks like a passing errand.

- `AttachDiskOptions.DiskProperties` is now a `string`, such as `"copy"`, and the struct no longer carries JSON tags because nothing is sent as a body. Before, it was a `map[string]interface{}`, but the director reads `disk_properties` as a string that defaults to empty.

- `ResolveProblemsRequest.MaxInFlight`, a string, is replaced by `MaxInFlightOverrides`, a `map[string]string` from an instance group name to its `max_in_flight` value, such as `"2"` or `"50%"`. Before, the field held one value for the whole deployment, which the director never read.

- `CreateLinkRequest.LinkConsumerID` is replaced by `ConsumerName`, the name of the external consumer, and the struct no longer carries JSON tags because it encodes itself. `LinkProviderID` is still a string. Before, the request named the consumer by an ID, which the director has no field for.

- `DeployedVariableEntry` now holds `Name` and `Version`, which replace `DeploymentName` and `VariableID`, and `DeployedVariableUsage.VariableName` is removed. Before, the fields were tagged `deployment_name`, `variable_id`, and `variable_name`, but the director sends only a `name` and a `version` for each deployment, so every field read empty.

- `ReleaseDetail.Versions` is now a `[]string` of version numbers. Before, it was a `[]ReleaseVersion`, but without a version the director lists plain version strings, so `Releases().Get` failed to decode every such answer.

- `CloudConfigs().Get`, `RuntimeConfigs().Get`, and `CPIConfigs().Get` now return `[]ConfigRevision`, whose fields are `Properties`, the config content, and `CreatedAt`. The `ConfigVersion` type is removed. Before, the calls decoded into `ConfigVersion`, but the director sends only `properties` and `created_at`, so the ID, name, type, content, team, and current fields were always empty and the content could not be read.

- `DiffOptions.Redact` is replaced by `NoRedact`, a `bool` that turns redaction off, and the struct no longer carries JSON tags because nothing is sent as a body. Before, the field was `Redact`, whose zero value meant no redaction, so a caller who wrote `&DiffOptions{}` got an unredacted diff.

- `CleanupDryRunResult` now holds lists, where `Cleanup().DryRun` used to return counts. `Releases` is a `[]CleanupRelease` of names and versions, `Stemcells` is a `[]Stemcell`, `CompiledPackages` is a `[]CleanupCompiledPackage`, `OrphanedDisks` is a `[]OrphanDisk`, `OrphanedVMs` is a `[]OrphanedVM`, and `ExportedReleases` and `DNSBlobs` are `[]string` of blobstore IDs. The `OrphanedNetworks` field is removed. Before, every field was an `int`, but the director sends a list for each one and never sends orphaned networks, so every dry run failed to decode.

- `DeploymentConfig` now holds the `ID` of the deployment as an `int`, its name as `Deployment`, and a `Config` of the new `DeploymentConfigInfo` type, which holds the config `ID` as an `int`, its `Type`, and its `Name`. Before, the type had a string `ID` and a top-level `Name` and `Type`, but the director sends the deployment ID, the deployment name, and a nested `config` object, so the config could not be read and the ID failed to decode.

- The `Path` field of `CertificateExpiry` is now tagged `certificate_path`. Before, it was tagged `path`, but the director sends the path of each certificate as `certificate_path`, so `GetCertificateExpiry` always returned an empty `Path`.

- `Stemcell.IsInUse` is now a method that reports whether `Deployments` holds any deployment, and `Stemcell` has a new `ID` field. Before, `IsInUse` was a `bool` field tagged `is_in_use`, but the director never sends it, so it was always false, and the stemcell ID was dropped.

- The error code constants now match the director's error table. `ErrorCodeTaskNotFound` is 10000, `ErrorCodeDirectorNotFound` is replaced by `ErrorCodeUserNotFound` (20000), and `ErrorCodeConfigTypeRequired` and `ErrorCodeConfigNameRequired` are replaced by `ErrorCodeBadConfigRequest` (440010). `ErrorCodeNotAuthenticated`, `ErrorCodeNotAuthorized`, `ErrorCodeBadRequest`, and `ErrorCodeServerError` are removed. Before, the constants held 60000 for a missing task, which is the code of an invalid package archive, and 10000 and 10001 for authentication, which are the codes of a missing task and a cancelled task. The director has no generic code for a bad request or a server error, and 190011 and 190012 are the codes of an unknown template and an invalid disk specification.

- `CreateEventRequest` no longer has the `User` and `TaskID` fields. Before, they were sent as `user` and `task`, but the director ignores both, taking the user from the caller's token and never reading a task, so a value set there was lost.

- `CloudConfigListOptions.Latest`, `RuntimeConfigListOptions.Latest`, `CPIConfigListOptions.Latest`, and `CPIConfigListOptions.Name` are removed. Before, they were sent as `latest` and `name` query parameters, but the director reads no `latest` on these routes and no `name` on the CPI route, so setting them changed nothing. Use `Limit: 1` for the current config.

- `ScanAndFixRequest` and `ScanAndFixJob` no longer carry JSON tags, because `CloudCheck().ScanAndFix` builds its own body and nothing encodes them. Before, the tags `jobs`, `name`, and `indices` described a body that is never sent, so a caller that marshals these types itself now gets the Go field names `Jobs`, `Name`, and `Instances`.

- `ResolveProblemsRequest.Resolutions` is now a `map[string]*string`, where a nil value is sent as JSON null and asks the director to apply the automatic resolution of that problem, as `bosh cck --auto` does. Before, it was a `map[string]string`, so a caller could not ask for the automatic resolution, and an empty string made the director fail with "Cannot find '' resolution". `CloudCheck().ResolveProblems` also returns `ErrResolutionsRequired` before sending when the request is nil or `Resolutions` is nil or empty, because the director calls `keys` on the resolutions and fails the task when it gets null.

- `ScanAndFixJob.Indices`, an `[]int`, is replaced by `Instances`, a `[]string` that names each instance by index, such as `"0"`, or by instance ID. Before, the field could hold only numbers, but the director also accepts an instance ID there and its resurrector sends IDs, so a caller could not scan an instance by ID.

- `Instance.ResurrectionPaused`, which `InstanceDetail` embeds, and `VMDetails.ResurrectionPaused` are removed. Before, they were tagged `resurrection_paused`, but the director dropped that column from its instances table and sends no such key for an instance or a VM, so both fields were always false and invited a per-instance reading the director no longer has. Use `Resurrection().Get` for the global state.

- `DeploymentConfigListOptions.DeploymentName`, a string, is replaced by `Deployments`, a `[]string` that `DeploymentConfigs().List` sends as one `deployment[]` value for each name. Nil options or an empty list now return `ErrDeploymentsRequired` before anything is sent. Before, the call accepted one name and sent nothing for nil options, and the director answers an empty list when it gets no deployment name, so a caller who expected every deployment config was told there were none.

- `ResurrectionState` now encodes as `{"resurrection": <bool>}`, where true means the resurrector is running, which is the document the director sends and `UnmarshalJSON` reads, so a marshalled state can be read back. Before, it encoded `Paused` as `resurrection_paused`, a key its own decoder rejected and the director never uses.

- `ReleaseDetail.Name` is removed. Before, it was tagged `name`, but `GET /releases/<name>` answers the packages, jobs, and versions and never the name, so the field was always empty. The caller already holds the name it passed to `Releases().Get`.

- `UpdateCloudConfigOptions.ExpectedLatestID` and `UpdateRuntimeConfigOptions.ExpectedLatestID` are removed. Before, a caller could set them, but nothing sent them and the director reads `expected_latest_id` only on the generic configs route, so a caller who set one believed a concurrent update was guarded when the new config overwrote it.

- `CleanupConfig.KeepOrphanedVMs` and `CleanupConfig.KeepOrphanedNetworks` are removed. Before, a caller could set them, but the director reads only `remove_all` and `keep_orphaned_disks`, and it deletes orphaned VMs and orphaned networks during a cleanup regardless, so a caller who set one lost the VMs or networks it meant to keep. Only orphaned disks can be kept, with `KeepOrphanedDisks`.

- `CleanupDryRunOptions` now hides both fields from `encoding/json`, because both options go in the query string and nothing is sent as a body. Before, `RemoveAll` and `KeepOrphanedDisks` were tagged `remove_all` and `keep_orphaned_disks`, so a caller who marshalled the options got a document the director never reads.

- `DeploymentsClient`, `InstancesClient`, `PackagesClient`, `ReleasesClient`, `StemcellsClient`, and `TasksClient` gained methods, so a mock or wrapper that implements any of them stops compiling until it adds them. The new methods are `DeploymentsClient.CertificateExpiry`, `InstancesClient.Get`, `PackagesClient.DownloadBlob`, `ReleasesClient.GetJob`, `ReleasesClient.UploadFile`, `StemcellsClient.UploadFile`, and `TasksClient.CancelMatching`.

- `ReleaseJob`, `CleanupDryRunResult`, and `DeploymentConfigListOptions` are no longer comparable, because each gained a slice field, so `==` on them or their use as a map key no longer compiles. Compare the fields you need, or use `reflect.DeepEqual`.

- `ReleaseJob`, `ReleasePackage`, `Problem`, `Stemcell`, `DiffOptions`, `CloudConfigListOptions`, `RuntimeConfigListOptions`, `CPIConfigListOptions`, `CleanupDryRunOptions`, `ConfigNotFoundError`, and `TransportError` gained fields, so a literal of one of them that lists its values without field names stops compiling. Write the literal with field names.

- `UploadReleaseOptions.Rebase`, `UploadReleaseOptions.Fix`, and `UploadStemcellOptions.Fix` are now tagged `json:"-"`, because they go in the query string, and `StemcellUploadCheck` loses its tags and encodes itself as `{"stemcell": {"name": ..., "version": ...}}` with no decoder. Before, `encoding/json` wrote `rebase`, `fix`, `stemcell_name`, and `stemcell_version`, so a caller that stores or logs these types as JSON gets a different document, and a stored `StemcellUploadCheck` cannot be read back.

- `CreateEventRequest` now encodes `Timestamp` as a string of epoch seconds and always encodes `object_name`, so `encoding/json` writes the same document the client sends, and a request survives a round trip. Before, the timestamp was a JSON number and an empty `ObjectName` was left out, so a caller that marshals the request itself gets a different document.

### Fixed

- `Disks().AttachDisk` now sends `PUT /disks/<disk_cid>/attachments`, escapes the disk CID in the path, sends `deployment`, `job`, `instance_id`, and a non-empty `disk_properties` as query parameters, and sends no body. It returns `ErrAttachDiskOptionsInvalid` before sending when the options are nil or `DiskCID`, `Deployment`, `Job`, or `InstanceID` is empty. Before, it sent `PUT /disks` with a JSON body, a route the director does not declare, so the call always failed.

- `Configs().Delete` now sends `DELETE /configs/<id>`, escapes the ID in the path, and returns a `*ConfigNotFoundError` for a 404. Before, it sent `DELETE /configs?id=<id>`, which the director rejects because that route requires `type` and `name`.

- `Deployments().Diff` now sends `POST /deployments/<name>/diff` with the raw manifest as a `text/yaml` body and sends `redact=false` as a query parameter only when `DiffOptions.NoRedact` is true. Before, it sent a JSON object with `manifest` and `redact` fields, which the director's YAML-only route does not match, so the call always got a 404.

- `CloudCheck().ResolveProblems` now sends the per-group limits as `max_in_flight_overrides`, an object from instance group name to value, and sends nothing when the map is empty. Before, it sent a single `max_in_flight` string, which the director ignores, so the limit never applied.

- `CloudCheck().ScanAndFix` now sends `jobs` as an object from instance group name to an array of instance indices or IDs, and merges two entries that name the same group. Before, it sent an array of `name` and `indices` objects, which makes the director fail with a 500.

- `Links().GetAddress` now sends each availability zone as its own `azs[]` query parameter, as in `azs[]=z1&azs[]=z2`. Before, it sent one `azs` parameter with the zones joined by commas, which the director rejects with a `LinkInvalidAzsError` because it accepts only an array.

- `Links().Create` now sends `link_provider_id` and a `link_consumer` object that holds `owner_object` with the consumer name and the type `external`, plus `network` when it is set. Before, it sent a `link_consumer_id` that the director ignores, so the director rejected every request because `link_consumer` was missing.

- `Instances().FetchLogs` now sends `LogOptions.Filters` as a `filters` query parameter, joined with commas, and sends nothing when no filter is set. Before, it dropped the filters, so every call fetched the whole log bundle.

- `Events().Create` now sends `CreateEventRequest.Timestamp` as a string of epoch seconds, such as `"1234567890"`, and leaves it out when it is zero. The tag on the field says so, so `encoding/json` encodes and decodes the request the same way and a request survives a round trip. Before, it sent a JSON number, but the director parses only strings, because it matches the value against a regex and then falls back to `Time.parse`, so the call failed with a 500 whenever a timestamp was set.

- `Releases().Upload` now sends `rebase=true` and `fix=true` as query parameters and keeps `location` and `sha1` in the JSON body. Before, it put all four in the body, but the director reads `rebase` and `fix` only from the query, so both options were silently ignored.

- `Stemcells().Upload` now sends `fix=true` as a query parameter and keeps `location` and `sha1` in the JSON body. Before, it put `fix` in the body, but the director reads it only from the query, so the option was silently ignored.

- `StemcellUploads().CheckUploadNeeded` now sends `{"stemcell": {"name": ..., "version": ...}}`, and `StemcellUploadCheck` encodes itself in that shape. Before, it sent `stemcell_name` and `stemcell_version` at the top level, which the director rejects as a missing `stemcell` field, so the call always failed with a 400.

- `CloudConfigs().Get`, `RuntimeConfigs().Get`, and `CPIConfigs().Get` now always send a `limit` query parameter, which is 1 unless the new `Limit` field of the list options is positive, so a nil options value returns the latest version as `bosh cloud-config` does. Before, they sent no limit, and the director answers 400 `limit is required` to a list request that has none.

- `CloudConfigs().Diff`, `RuntimeConfigs().Diff`, and `CPIConfigs().Diff` now send `POST /<kind>_configs/diff` with the raw config as a `text/yaml` body. Before, they sent a JSON object with `manifest` and `redact` fields, which the director's YAML-only routes do not match, so every call got a 404.

- `RuntimeConfigs().Diff` and `CPIConfigs().Diff` now send `redact=false` as a query parameter only when `DiffOptions.NoRedact` is true, and `CloudConfigs().Diff` ignores the options because the director has no redact option for cloud configs. Before, the three calls put a `redact` field in the body, which the director never reads, so the runtime and CPI diffs were always redacted.

- `Deployments().Diff`, `RuntimeConfigs().Diff`, and `CPIConfigs().Diff` now redact secrets in the diff for a zero-value `DiffOptions` as well as for nil options, and send `redact=false` only when `NoRedact` is true. Before, `&DiffOptions{}` sent `redact=false`, so the diff came back unredacted and could carry secrets into logs.

- `Resurrection().Get` now reads the `resurrection` field of `GET /resurrection`, where true means the resurrector is running, and returns the opposite as the paused state. It returns an error when the answer has no such field. Before, it read a `resurrection_paused` field the director never sends, so it always reported that resurrection was not paused.

- `Networks().ListOrphaned` now sends `GET /networks?orphaned=true`. Before, it sent `GET /networks` with no query, and the director answers 500 `listing active networks is not implemented` unless the `orphaned` parameter is set.

- `Cleanup().DryRun` now sends `keep_orphaned_disks=true` when the new `CleanupDryRunOptions.KeepOrphanedDisks` is set, so the preview leaves orphaned disks out as a cleanup that keeps them would. Before, the options had no such field, so a caller could not preview a cleanup that keeps its disks and was shown every orphaned disk.

- `DeploymentConfigs().List` now sends the deployment name as `deployment[]`, so the director filters the configs by that deployment. Before, it sent `deployment_name`, which the director never reads, so it looked for no deployment at all.

- `CloudConfigs().Diff` and `RuntimeConfigs().Diff` now send `DiffOptions.Name` as the `name` query parameter, so the diff compares against the config of that name. Before, `DiffOptions` had no name and the director compared every diff against the config named `default`. The CPI and deployment diffs ignore the name, as the director reads none there.

- `Releases().Get` now decodes everything the director sends for a version. A `ReleaseJob` has `BlobstoreID`, `Consumes`, and `Provides`, and a `ReleasePackage` has `BlobstoreID` and `CompiledPackages`, a list of the new `CompiledPackage` type with the stemcell, SHA1, and blobstore ID of each compiled package. A `ReleaseJob` also has `Packages`, the names of the packages a job uses, which the director sends when no version is given. Before, the types dropped these fields, so a caller could not find a blobstore ID or a compiled package.

- `Instances().FetchLogs` now sends `type=job` when `LogOptions.Type` is empty or the options are nil, as `bosh logs` does. Before, it sent no `type`, the director passed an empty log type to the agent, and the log task failed with an invalid log type.

- `EventListOptions.AfterTime` is now sent as `after_time` when `After` is empty. Before, the field was never read, so a caller who set it got an unfiltered event list with no error. `After` wins when both are set, and `AfterTime` is marked deprecated in favour of `After`.

- `Cleanup().Cleanup` now treats a nil request as the zero `CleanupRequest`, which is `remove_all` false. Before, it sent the JSON `null`, and the director failed on it with a 500.

- `Releases().Get` and `Delete`, `Stemcells().Delete`, `Networks().DeleteOrphaned`, and every other method that puts a caller's name or ID into a request path now return `ErrPathSegmentInvalid` for an empty, `.`, or `..` segment instead of sending it. Before, `Releases().Delete("")` sent `DELETE /releases/` and `..` climbed out of the collection, because the director's router and nginx normalise dot segments. A method that already had its own empty-value error, such as `ErrDiskNameRequired`, still returns that for an empty value.

### Behaviour changes

These changes compile without edits, but the code now behaves differently, so read them before you upgrade.

- `IsNotFound` is now true for a 404 answer that carries any director code, so a missing task (10000), release, stemcell, job, or config is recognised. `IsUnauthorized` is now true for a 401 that does not carry code 600000, which is how the director answers a token or credentials it did not accept. `IsForbidden` is now true for a 403, such as code 810009 for a link provider that is not shared, and for a 401 with code 600000, which the director sends when a valid token lacks the scope a route needs, so a 401 with that code is no longer a reason to log in again. Before, `IsNotFound` matched only the codes 20000, 60000, and 70000, so it missed a real task 404, and `IsUnauthorized` and `IsForbidden` matched the codes 10000 and 10001, so a missing task was reported as an authentication error.

- `Deployments().Diff`, `Configs().Diff`, `CloudConfigs().Diff`, `RuntimeConfigs().Diff`, and `CPIConfigs().Diff` now return a `*DiffError` when the answer holds an `error` field, which the generic `Configs().Diff` route sends with a 400, and return no diff. `Error()` gives the first line of the director's message, and the `Message` field keeps the full text, including the Ruby backtrace the director appends, so a caller can test for the failure with `errors.As`. Before, `Deployments().Diff`, `CloudConfigs().Diff`, `RuntimeConfigs().Diff`, and `CPIConfigs().Diff` returned an empty diff with a nil error, because the director reports a failed diff with a 200, and `Configs().Diff` returned the `*APIError` for the 400. The 400 form keeps a message of up to 64 KiB whole, where an `APIError` keeps 1 KiB of other bodies, and a message past that stays an `*APIError`. The `*DiffError` from the 400 form unwraps to that `*APIError`, so `errors.As` for an `*APIError` keeps working on `Configs().Diff`.

- A 401 with code 600000 no longer makes the client replace its token and send the request again. The director sends that code when a valid token lacks the scope a route needs, and a new token for the same UAA client carries the same scopes, so the resend always failed the same way. A 401 without the code still replaces the token and resends the request once, as before.

- `Configs().Get` and `Configs().Delete` now return a `*ConfigNotFoundError` that names the method the director answered, in the new `Method` field and in its message, and that unwraps to the `*APIError` of the answer, so `errors.As` finds the status, code, and description, and `IsRouteNotFound` is false for a missing config, so it can tell a route the director does not serve from a missing config. Before, the message always said GET, even after a failed delete, and the original error was dropped.

- `Configs().Get` and `Configs().Delete` now return `ErrConfigIDInvalid` before sending when the ID is not a decimal integer, such as an empty ID, `.`, `..`, or one with a slash. Before, an empty ID sent `GET /configs/`, the list route, or `DELETE /configs/`, which is the director's delete-by-type-and-name route and answered a 400 about a missing `type`, and an ID of dots or slashes could reach a different route.

- `Releases().Upload` and `Stemcells().Upload` now return `ErrUploadLocationRequired` before sending when the options are nil or `URL` is empty. Before, they sent an empty JSON object, and the director queued a task that failed later because it reads the tarball location from the body. To send a tarball from disk, use `UploadFile`.

- `Instances().FetchLogs` now returns `ErrLogFilterInvalid` before sending when a `LogOptions.Filters` entry holds whitespace or a comma. Before, it sent the entry as it was, and the director split it on those characters, so a filter such as `my logs/*.log` arrived as the two filters `my` and `logs/*.log`.

- `Events().Create` now returns `ErrEventFieldRequired` before sending when the request is nil or `Action`, `ObjectType`, or `ObjectName` is empty, and sends `object_name` whenever it is set. Before, it left an empty name out and the director answered 400 `Action, object_type, object_name are required`, and the director keeps an empty value but drops it when it reads the event back, so a missing name was never reported.

## [0.283.7] - 2026-10-07

### Breaking

- `ConfigEntry.Teams` and `ConfigVersion.Teams` are replaced by `Team`, a string that is empty when the config belongs to no team. Before, the field was a `[]string` tagged `teams`, but the director sends a single `team` that is a string or null, so the team never decoded.

### Fixed

- `Configs().Get` now reads one config with `GET /configs/<id>`, escapes the ID in the path, decodes the single object the director answers with, and returns a `*ConfigNotFoundError` for a 404. Before, it sent `GET /configs?id=<id>`, which the director's list route ignores, so the call failed or returned the wrong config.

## [0.283.6] - 2026-10-06

### Breaking

- `Info.Features` now decodes the shape a real director sends, a map from the feature name to an object with a boolean `status` and an optional `extras` object. `Features` is now `map[string]Feature`, and `Feature` holds `Status` and `Extras`. Before, every feature read false against a real director.

- The `Features` struct fields `DNSEnabled`, `ConfigServer`, `LocalDNS`, `SNATEnabled`, and `CompiledPackageCache` are removed, along with the `ConfigServerStatus`, `LocalDNSStatus`, and `CPCStatus` types. Call `Features.Enabled(name)` with a name such as `local_dns`, `power_dns`, `snapshots`, `config_server`, `dns`, or `compiled_package_cache`, and read details from `Features[name].Extras`.

## [0.283.5] - 2026-10-06

### Behaviour changes

These changes compile without edits, but the code now behaves differently, so read them before you upgrade.

- Every mutation that starts a task now makes exactly one request. The client reads the task ID from the `Location` header of the director's 302 and returns a queued `Task` that holds the ID, so call `Tasks().Get` when you need the description.

- A request that starts a task and gets any answer other than that redirect now returns an error. A 200 with some other body returns a `*TaskAnswerError`, and any other 3xx returns a `*RedirectError`, because the client never follows a redirect.

- `POST`, `PUT`, `PATCH`, and `DELETE` requests are no longer resent after a failure. The client retries one only when it provably never left the machine, which means a dial failure, a DNS failure, or a TLS handshake failure before any header was written.

- The three GETs that start a director task follow the same rule as mutations. They are `VMs().ListDetailed`, `Instances().ListDetailed`, and `Instances().FetchLogs`, and each goes out on its own connection so that Go's HTTP client cannot replay it.

- A request that gets no answer now returns a `*TransportError`, and `IsOutcomeUnknown` reports when a mutation may have reached the director. The client never resends such a request, so look the task up by its context ID before you try again.

- `Config.RetryMax` of 0 now means one attempt and no retry, where it used to mean 3 retries without saying so. There is no implicit default any more, so set it explicitly, as the convenience constructors and the examples do with 3.

- A GET is no longer retried after an HTTP 500, and a certificate verification failure is never retried. Reads still retry on dial errors, connection resets, timeouts, and HTTP 429, 502, 503, and 504, and a `Retry-After` header is honoured up to `RetryWaitMax`.

- A director error answer is now an `*APIError` that carries `StatusCode`, `Method`, and `Path`, and its message names the request, the status, the director's code, and its description. A body that is not the director's JSON error shape becomes the description, trimmed and cut to 1 KiB.

- `IsNotFound` no longer matches a plain 404. It is true only for a director JSON error with code 20000, 60000, or 70000, and for a `*ConfigNotFoundError`, while `IsRouteNotFound` reports the plain 404 that the director sends for a route it does not serve.

- `IsUnauthorized` and `IsForbidden` now also match a bare 401 or 403 that has no JSON code.

- `Tasks().Cancel` now reaches the director by sending `DELETE /task/{id}`, where it used to send `DELETE /tasks/{id}`. The director answers that route with a 404, so no earlier cancel cancelled anything. A task that is no longer queued or processing returns a `*TaskStateError` that names its state.

- `PollUntilComplete` has no hidden 30-minute deadline. A zero `PollOptions.Timeout` now leaves the context as the only bound, and a positive value still ends the wait after that long with a `*TaskWaitError`.

- `PollUntilComplete` checks the task right away instead of after the first interval, and it treats the `timeout` state as terminal. A task that ends in `error`, `cancelled`, or `timeout` comes back together with a `*TaskError` that holds the final task.

- The UAA token request sends no `scope`. UAA grants the client's own authorities, as the bosh CLI does, so a client that holds a director-specific scope rather than `bosh.admin` now works.

- Building a client sends no request, and `boshclient.New` works on a copy of the config. The first request that needs credentials reads the UAA URL from `/info`, so an unreachable director or a director with no UAA now fails that request with an `*AuthError` instead of failing construction.

- `AuthFromConfig` picks one credential source when the client is built, so an `AccessToken` that the director rejects is no longer replaced by client credentials. The 401 error now says to supply a fresh `AccessToken` or to drop it.

- When the config uses client credentials with `AuthFromConfig` and the director's `/info` names HTTP Basic, the first request now fails with an `*AuthError` that points at `AuthDiscover`. It used to fail construction with `ErrNoUAAEndpoint`. Set `Config.Auth` to `AuthDiscover` to let the director choose.

- `GetInfo` sends no credentials, as the bosh CLI does, so `Info.User` is always empty.

- When the director answers 401, the client replaces the token that the rejected request carried and sends the request once more, and many 401s for one token cause one token request. A request sent with HTTP Basic or a static `AccessToken` is not resent.

- Token requests to UAA now retry up to `RetryMax` times on dial errors, timeouts, connection resets, EOF, and 5xx answers. A token grant has no side effects, so a resend only mints a second token.

- `CACert` and `SkipTLSVerify` now apply to every request. Before, `CACert` was never read and `SkipTLSVerify` reached only the `/info` discovery request, so the 0.283.1 entry about TLS configuration with an optional CA certificate was not true of director requests.

- All requests share one transport that trusts the system roots plus `CACert` and requires TLS 1.2 or later. Dialing is limited to 30 seconds, the TLS handshake to 10 seconds, and the wait for response headers to `HTTPTimeout`, which is 60 seconds when it is zero.

- Job-state and log requests now send a path segment that is exactly `*` unescaped, as the bosh CLI does, where they used to send `%2A`. This corrects the 0.283.4 entry below, which says that the director decodes `%2A` back to `*`, and that entry stays as released.

- The client sends `X-Bosh-Context-Id` only when the request's context holds an ID, and it refuses an ID that is longer than 64 characters or holds a byte outside printable ASCII. The 0.283.1 entry about `X-Bosh-Context-Id` support described the client-wide `Config.ContextID`, which is gone.

- `Configs().List` now sends `latest=true` or `latest=false` on every call, and a nil options value sends `latest=false`, which lists every version of every config. Set `ConfigListOptions.Latest` to get only the current configs.

- A director error no longer repeats the credentials the request carried. A director, or a proxy in front of it, that echoes the request headers used to put the bearer token, or the `Basic` value with its base64 payload and the raw password, into the description of an `*APIError`, so the error text, a log line, or a `%+v` print could leak it. The client now replaces the token and its full `Bearer <token>` form, or the full `Basic <payload>` form, the payload, and the password, with `[REDACTED]` before it stores the description, for ordinary requests and for downloads. It also hides them in the body that `RequireTask` keeps in a `*TaskAnswerError`, and in the response body that the debug log prints.

- The message of an `*APIError` no longer ends in a dangling colon. It leaves out `(code N)` when the director sent no code, and it leaves out the colon and description when the description is empty, so a bare 401 reads `BOSH director answered GET /deployments with HTTP 401`. A body that is cut to 1 KiB now ends in `…(truncated)`, so a reader can tell the director sent more.

- When the director answers 401 to the single resend that follows a token refresh, the error now says that a freshly issued token was also rejected. It names the likely causes, which are that the UAA client lacks the authority the director requires, which is likelier now that the token request sends no scope, or that the director trusts a different UAA. The `*APIError` is still in the chain, so `errors.As` and `IsUnauthorized` work as before.

- `Resources().Download` refuses the blobstore IDs `.` and `..`, with an error that names the ID, before it sends anything. A path of dots is read as the current or the parent path, so the request would have reached `/` instead of a resource.

- Building a client with no `CACert` now fails when the operating system's certificate roots cannot be loaded, and the error says so. Before, the client carried on with an empty set of roots, and every request then failed with an unknown-authority error that gave no hint of the cause. A client built with `SkipTLSVerify` set does not need the roots, so it still builds. A client with `CACert` set also still builds, because it can trust `CACert` alone, and it logs a warning through `Config.Logger` when there is one. The error is for a client that has neither, and it suggests setting `CACert`.

- `CACert` is now read as PEM text when it holds a `-----BEGIN` marker anywhere, where it used to be read as PEM only when it started with one. PEM text with details before it, such as the output of `openssl x509 -text`, no longer fails as an unreadable file path. When a value is neither PEM nor a readable file, the error quotes only the first 120 bytes of it.

- A `CACert` bundle with a certificate block that is corrupt or cut short now fails construction with an error that wraps `ErrInvalidCACert` and names the block. Before, the bundle was accepted as long as one block was good, and the CA in the damaged block was left out without a word.

### Breaking

These changes fail to compile, or they change a type, so each one names its replacement.

- `Config.ContextID`, `DeployOptions.ContextID`, and `DeleteDeploymentOptions.ContextID` are removed. Put an ID on the request's context with `boshapi.WithContextID(ctx, id)`, and the client sends it in `X-Bosh-Context-Id`.

- `TaskListOptions.Type` is removed, because the director's task list has no type filter. Filter the tasks that come back instead.

- `ErrTaskTimeout`, `ErrTaskCancelled`, and `ErrTaskFailed` are removed. Use `errors.As` with a `*TaskError` and read `Task.State`, or with a `*TaskWaitError` when the wait stopped before the task did.

- The sentinel `*APIError` values `ErrNotAuthenticated`, `ErrNotAuthorized`, `ErrDirectorNotFound`, `ErrBadRequest`, `ErrServerError`, `ErrTaskNotFound`, `ErrDeploymentNotFound`, `ErrConfigTypeRequired`, and `ErrConfigNameRequired` are removed, because `errors.Is` could never match them against a freshly built error. Use `IsNotFound`, `IsUnauthorized`, and `IsForbidden`, or use `errors.As` with an `*APIError` and compare its `Code` with the `ErrorCode` constants.

- `ErrDirectorInfoRequest` is removed. A failed discovery is now an `*AuthError` with `Stage` set to `discovery`, and it unwraps to the `*APIError` or `*TransportError` behind it.

- `DefaultHTTPTimeout` is removed. `Config.HTTPTimeout` is 60 seconds when it is zero, so set the field for any other value.

- `SSHResult.Index` is now an `*int`, because the director can report a null index. Check it for nil before you read it.

- `DeploymentOperationsClient` gains `Resources()`, and `SSHClient` gains `Cleanup`. A mock or wrapper that implements either interface needs the new methods.

- The `internal` token-manager API is removed, which means `NewWithTokenManager`, `GetToken`, `GetTokenManager`, and `http.WithBasicAuth`. Nothing outside the module could import them, so only code inside the module is affected.

- `ErrSkipTLSOnlyInDev` and `ErrNotImplemented` are removed, because nothing in the client ever returned them. `SkipTLSVerify` is honoured wherever it is set, and no method returns a not-implemented error, so there is nothing to replace them with.

Two dormant applications that import boshapi through local `replace` directives already fail to build. They will need these replacements if they are revived.

### Added

- `AuthMode` with the values `AuthFromConfig` and `AuthDiscover`, the `Config.Auth` field that selects one, and `ErrInvalidAuthConfig` for a config that does not fit its mode. `AuthDiscover` sends `ClientID` and `ClientSecret` as UAA client credentials or as HTTP Basic, whichever `/info` asks for.

- `AuthError`, returned for a request that could not be authenticated, with the `AuthStageDiscovery` and `AuthStageToken` stages. It names the director, the token URL, and UAA's status, error code, and description, and it never holds the client secret or a token.

- `ErrInvalidCACert`, which a failed construction wraps when `Config.CACert` is neither PEM text nor a readable PEM file with at least one certificate.

- `TransportError`, `RedirectError`, and `TaskAnswerError`, which say what the client sent, what came back, and what to check, together with `IsOutcomeUnknown` to tell a mutation that may have reached the director from one that did not.

- `WithoutRetries` to send one request exactly once whatever its method, and `RetriesDisabled` to read the marker.

- `WithContextID` and `ContextIDFrom` for the per-request context ID. `WithContextID` panics on an empty ID, because an empty ID would silently turn off the correlation.

- `IsRouteNotFound`, `ConfigNotFoundError`, and `ErrNotFound`, so that a missing route, a missing resource, and a config that is absent from a list can be told apart.

- `TaskError`, `TaskWaitError`, and `TaskStateError`, which carry the final task, the last state read before a wait stopped, and the state of a task that could not be cancelled.

- `Resources().Download`, with the `ResourcesClient` interface and `ErrBlobstoreIDRequired`, which streams `GET /resources/{id}` so that a large resource is never held in memory. `HTTPTimeout` bounds only the wait for headers, and the request's context bounds the body.

- `ConfigListOptions.Limit`, sent as `limit` when it is positive.

- `SSHClient.Cleanup`, `SSHParams.UserRegex`, the `GatewayUser` and `GatewayHost` fields on `SSHResult`, and `ParseSSHResults` for the output of a setup task.

- `ParseVMDetails` with `VMDetails`, `VMStemcell`, and `VMVitals` for the output of a `format=full` listing, and `ParseErrandResults` with `ErrandResult` and `ErrandLogs` for the output of an errand run. `CPUInfo` also gains `Sys`, `User`, and `Wait`.

- README sections on TLS, the request timeout, and authentication modes, plus a "Retries and Idempotency" section on how the client treats reads, task-creating reads, mutations, and token requests.

### Fixed

- `RunErrandOptions` now marshals `keep-alive`, `when-changed`, and `instances`, the keys the director reads. Before, the first two went out with underscores and were ignored, and `Run` now always sends all three keys, because a null body or a missing `instances` key makes the director answer 500 with an empty body.

- `SSHTarget` now sends `ids` as an empty array when there are none, and it leaves out an empty `job`, which the director would read as a filter that matches no instance group.

- The README said that `HTTPTimeout` defaults to 30 seconds. The default is 60 seconds, and the README now says so.

## [0.283.4] - 2026-09-03

### Added

- `boshapi.ErrDirectorInfoRequest`, returned (wrapped, matchable with `errors.Is`) when the Director's `/info` endpoint used for UAA discovery responds with a non-200 status.

### Changed

- Raised the Go floor to `go 1.27.1`; `README` now says "Requires Go 1.27.1 or later."

- All caller-supplied URL path segments are now percent-encoded with `url.PathEscape` before the request is built, and `buildURL` preserves the escaped form, fixing cases where a name containing `/`, a space, or `%` produced a wrong path; reserved characters such as `*` are encoded too, so the all-jobs wildcard is sent on the wire as `%2A`, which the director decodes back to `*`, and a name supplied already percent-encoded is encoded again, matching prior behavior.

- Cleared all golangci-lint findings across source, tests, and examples; `.golangci.yml` now sets `issues.max-same-issues: 0` and `issues.max-issues-per-linter: 0` so the default run reports every finding, with forbidigo excluded under `examples/` because printing is the point of an example.

## [0.283.3] - 2026-09-03

Tracks the BOSH Director API as of director v283.1.8.

### Added

- `DynamicDisksClient.List`, returning the dynamic disks known to the
  director via `GET /dynamic_disks` (director v283.1.2+)

- `DynamicDisksClient.Create`, creating a dynamic disk in a deployment's
  availability zone without attaching it, via the new
  `CreateDynamicDiskRequest` type (director v283.1.2+)

- `DynamicDisksClient.Attach`, attaching an existing dynamic disk to an
  instance via the new `AttachDynamicDiskRequest` type (director
  v283.1.2+)

- `DynamicDisk` type describing a dynamic disk as returned by `List`

- Sentinel errors `ErrCreateRequestRequired`, `ErrAttachRequestRequired`,
  `ErrDeploymentNameRequired`, and `ErrAZRequired` for client-side
  validation of the new `Create` and `Attach` requests

### Changed

- Bumped `github.com/stretchr/testify` from v1.11.1 to v1.12.1; indirect
  modules were refreshed accordingly, replacing `gopkg.in/yaml.v3` with
  `go.yaml.in/yaml/v3` and dropping the now-unused `go-spew` and
  `go-difflib` indirect dependencies

- `make deps-update` now runs `go get -u -t ./...` so test-only
  dependencies, such as `testify`, are included in dependency upgrades

## [0.283.2] - 2026-07-16

### Added

- `ForceLatestVariables` option on `DeployOptions`, mapping to the
  `force_latest_variables` query parameter on `POST /deployments`

- Per-instance action methods on `InstancesClient` — `StopInstance`,
  `StartInstance`, `RestartInstance`, and `RecreateInstance` — covering
  `POST /deployments/{deployment}/instance_groups/{group}/{id}/actions/*`
  with the action-specific options (`skip_drain`, `hard`,
  `ignore_unresponsive_agent`)

- Client-side validation of required fields on `DynamicDisksClient.Provide`
  (`instance_id`, `disk_name`, `disk_pool_name`, `disk_size` at least 1),
  mirroring the director's constraints, with new sentinel errors
  `ErrProvideRequestRequired`, `ErrInstanceIDRequired`,
  `ErrDiskPoolNameRequired`, and `ErrDiskSizeInvalid`

## [0.283.1] - 2026-07-16

First tagged release. Tracks the BOSH Director API as of director v283.1.0.

### Added

- Initial release of the BOSH Director API Go client library

- Support for all 31 BOSH Director API resource groups

- OAuth2 client credentials authentication via UAA

- HTTP Basic Authentication support

- Automatic UAA endpoint discovery from Director /info

- Async task polling with configurable interval and timeout

- YAML body support for deployment manifests and config uploads

- Task redirect handling (302 -> task ID extraction)

- Retry logic with configurable max retries and backoff

- TLS configuration with optional CA certificate

- X-Bosh-Context-Id header support for tracking related operations

- Example programs for basic usage, deployments, and tasks

- `DynamicDisksClient` with `Provide`, `Detach`, and `Delete` operations for
  the `/dynamic_disks` endpoints introduced in director v283.0.0

- `RecreateVMsCreatedBefore` option on `DeployOptions` and
  `UpdateStateOptions`, mapping to the `recreate_vms_created_before` query
  parameter (director v283.0.0+) with client-side RFC 3339 and
  recreate-state validation

- `InstancesClient.UpdateJobState` for job-level state changes
  (`PUT /deployments/{deployment}/jobs/{job}`, job may be `*`), the only
  route that accepts `recreate_vms_created_before`

- `PutYAML` HTTP helper for YAML `PUT` requests with query parameters

### Fixed

Relative to earlier untagged commits on `main`:

- `DeploymentsClient.Deploy` now transmits `DeployOptions` as query
  parameters; previously all deploy options were silently ignored

- `InstancesClient.UpdateState` (and `Stop`/`Start`/`Restart`/`Recreate`) now
  send state-change options as query parameters with an empty YAML body, as
  the director expects; previously options were sent as a JSON body that the
  director interpreted as a deployment manifest

- `UpdateStateOptions.Hard` with state `stopped` now translates to state
  `detached` (hard stop) instead of being ignored
