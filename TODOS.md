# TODOs

## Build, test, and development tooling

- [ ] Add a `test` target to `Makefile`; `README.md` documents `make test`, but no target exists.
- [ ] Make `all` run the checks its documentation promises, or update the documentation to match its behavior.
- [ ] Fix `make run`: it currently runs the API and then the CLI sequentially, and does not build either binary first.
- [ ] Add or remove the documented `watch` target. `.air.toml` currently points Air at `./main`, while `make build` outputs `bin/api` and `bin/cli`.
- [ ] Add automated tests; there are currently no `_test.go` files.
- [ ] Add tests for route-name and config validation, deploy-request validation, HTTP handlers and authentication, client response handling, proxy rendering, state persistence/transitions, port allocation, and AWS error/rollback paths.

## Configuration and process startup

- [ ] Persist the configured `AUTH_TOKEN` when creating a new state file. `NewStore` initializes it, but the missing-file path replaces `Data` without the token.
- [ ] Define how configured and persisted auth tokens are reconciled when loading an existing state file; currently the token from the file silently takes precedence.
- [ ] Load `.env` consistently for both executables if local dotenv configuration is supported. The dotenv autoload import is currently only in the server package.
- [ ] Reconcile `.env.example` variable names and defaults with `internal/config.LoadConfig` (including `APP_SCHEME`).
- [ ] Return startup errors from server construction instead of terminating the process with `log.Fatalf`; allow callers and tests to handle configuration, directory, store, and proxy initialization errors.
- [ ] Review `Config.ServiceURL` error handling instead of discarding the `url.Parse` error.
- [ ] Decide whether non-production configurations require authentication. An empty configured token currently makes a missing `Authorization` header compare equal and pass authentication.
- [ ] Parse and validate the `Authorization` header as a Bearer token; the current prefix trim also accepts a raw token without the `Bearer ` scheme.
- [ ] Make the API URL used by the CLI configurable from provisioned resources. `init` does not persist or report a usable API endpoint, and CLI commands otherwise use the configured base URL (defaulting to localhost).

## HTTP API and CLI

- [ ] Limit request-body size and reject trailing JSON values and unknown fields in deploy requests.
- [ ] Return meaningful HTTP error statuses for deploy and stop failures. Both handlers currently stream errors after the response has begun, so failures can still be returned with HTTP 200.
- [ ] Honor the stop request's context instead of using `context.Background()`.
- [ ] Reconcile app state if stopping a container succeeds but proxy synchronization fails; the current handler records the release stopped before syncing the proxy.
- [ ] Add a health/readiness endpoint for process and dependency checks.
- [ ] Restrict CORS origins, methods, and headers to the API contract instead of allowing every origin and a broad set of methods.
- [ ] Add request-context support to `client.Client` calls so caller cancellation and deadlines can propagate.
- [ ] Handle streamed response limits and completion explicitly; `bufio.Scanner` has a default token limit and the client treats the last line beginning with `ERROR:` as the only failure signal.
- [ ] Return a stop-specific error from `Client.Stop` instead of reporting `deploy failed`.
- [ ] Add CLI support for passing deploy environment variables, or remove the unsupported environment input from the public API contract.
- [ ] Parse and return errors from `init` flag handling instead of using `flag.ExitOnError` and ignoring `Parse`'s result.
- [ ] Propagate initialization and destruction errors to the CLI. `initCmd` currently returns `nil` when AWS client setup fails; `destroyCmd` removes local resource metadata even when AWS cleanup fails because `Destroy` cannot return an error.
- [ ] Remove the unused `config.Config` parameter from `destroyCmd`.
- [ ] Make CLI resource-file writes atomic and validate loaded resource metadata before using it.

## Deployment and Docker lifecycle

- [ ] Make `WaitHealthy` probe the deployed app on its allocated host port. Its `port` parameter is unused and the current URL points at the control-plane service.
- [ ] Define accepted health-check status codes and use request contexts; any status below 500 currently counts as healthy, and the HTTP request itself is not bound to the caller's context.
- [ ] Return useful health-check diagnostics, including the last connection/status error, and drain or close response bodies correctly.
- [ ] Make `appURL` use the deployed release's host port in local mode and respect the configured scheme where applicable.
- [ ] Make proxy upstreams use the active release's host port, not the app's container port.
- [ ] Render routes only for apps with an active, running release; stopped apps currently remain routable.
- [ ] Serialize deploy/stop operations per app or otherwise protect release transitions from concurrent requests.
- [ ] Make release-state updates, proxy changes, and container cleanup recoverable when any step fails; ignored cleanup and persistence errors can leave state inconsistent with running containers.
- [ ] Reserve host ports atomically or handle the race between checking a port with `net.Listen` and Docker binding it.
- [ ] Preserve and report Docker stop/log cleanup errors where they affect deployment state; `StreamLogs` currently discards command errors.
- [ ] Remove or explicitly retain stopped/failed containers, images, and env files according to a defined release-retention policy.
- [ ] Make Docker resource limits configurable or document and validate the current fixed CPU and memory limits.
- [ ] Distinguish Dockerfile-not-found from other `os.Stat` errors in `Build`.
- [ ] Support commit-SHA deploy refs or narrow the request/CLI contract; `Clone` uses `git clone --branch`, while the CLI describes refs as including commits.
- [ ] Validate Git refs with Git's ref rules rather than only the current partial regular expression.
- [ ] Clarify and correct the `StopContainer` parameter name: it is passed as a Docker container name, not an image.

## State and persistence

- [ ] Return immutable snapshots or deep copies from `Get`, `CurrentRelease`, and `List`; current results expose pointers, maps, or slices backed by mutable store state after the mutex is released.
- [ ] Prevent in-memory state from diverging when a mutation succeeds but saving the JSON file fails; `Update` currently leaves the mutation applied in memory.
- [ ] Make state writes durable and safe across processes: use unique temporary files, clean up failed writes, sync the containing directory as needed, and define cross-process locking behavior.
- [ ] Validate persisted state on load and define a migration/versioning strategy for state-file schema changes.
- [ ] Validate that `SetCurrent` refers to an existing release and enforce valid release-state transitions.
- [ ] Return deterministic app ordering from list operations where stable CLI/API output is required.
- [ ] Protect all state reads and writes consistently, including access to the auth token if it can change.

## Reverse proxy

- [ ] Render routes using the active release host port and exclude stopped, failed, and building releases.
- [ ] Validate generated Caddy configuration before reloading it.
- [ ] Distinguish “Caddy container does not exist” from Docker inspection failures in `Ensure`; all inspection errors currently fall through to attempting a new container.
- [ ] Keep the on-disk Caddyfile and active Caddy configuration consistent when reload fails, including when no previous file could be read.
- [ ] Reconcile proxy state after failed deployment, stop, or startup synchronization instead of leaving route and release state potentially divergent.

## AWS provisioning and teardown

- [ ] Set `Resources.Region` during provisioning so the saved resource record contains the region required by `destroy`.
- [ ] Wait for the instance to reach a usable state and obtain/report its public endpoint; provisioning currently returns after `RunInstances` with only an instance ID.
- [ ] Complete the public-address lifecycle or remove the unused `AllocationID` and `PublicIP` fields.
- [ ] Install, configure, and start the Zeroku API service in user data, including its runtime configuration and secure token delivery; the current script installs Docker and Git only.
- [ ] Roll back resources created by partially failed operations. A security group can leak if ingress authorization fails, and a key pair can leak if writing its private key fails before its name is recorded for cleanup.
- [ ] Return aggregated cleanup errors from `Infra.Destroy` and retain the local resource record until cleanup succeeds.
- [ ] Make cleanup dependency-aware: do not proceed as if teardown succeeded when instance termination fails.
- [ ] Honor context cancellation during security-group retry delays and use bounded, state-aware retries instead of fixed sleeps.
- [ ] Return/report errors from deleting the local PEM file; `deleteKeyPair` currently ignores `os.Remove` errors.
- [ ] Make partial provisioning cleanup safe when AWS resources were created but their IDs were not yet copied into `Resources`.
- [ ] Define and test the required IAM role/permissions, network rules, subnet selection, resource tags, and instance bootstrap configuration.

## Deployment behavior and observability

- [ ] Define behavior for failed builds, failed health checks, failed proxy updates, and failed cleanup, and ensure each path leaves accurate persisted state.
- [ ] Add structured, actionable logs for AWS, Docker, state, and proxy failures while avoiding secrets such as auth tokens and environment values.
- [ ] Add end-to-end verification for local deploy, health check, proxy routing, stop, restart, and failed-deploy recovery.
