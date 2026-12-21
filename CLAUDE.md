# Stash Fork

This is the public `Morrison65/stash` fork of `stashapp/stash`, on the `microservices` branch. In this workspace it supplies the Stash application used by the live microservice stack; it is separate from the deployment and configuration repositories.

## How it fits with the workspace

- `docker-workspace` owns Compose, image versions, builds, and operational scripts. Its `infra/compose.microservices.yaml` builds and runs this fork as the `stashms-*` services.
- `stash/config` is the runtime configuration and extension snapshot mounted into Stash at `/root/.stash`. Author locally developed plugins and scrapers in `stash-extensions`, then deploy their copies there; do not edit deployed copies as their source.
- For deployment details or operational safeguards, read the root [`CLAUDE.md`](../CLAUDE.md) and [`docker-workspace/CLAUDE.md`](../docker-workspace/CLAUDE.md). For upstream contribution conventions, read [`docs/CONTRIBUTING.md`](docs/CONTRIBUTING.md).

## Working in this fork

- Keep changes in this repository focused on Stash application code and the microservice fork. Keep Compose, runtime configuration, and extension source changes in their owning repositories.
- `origin` is the personal fork and `upstream` is `stashapp/stash`. Work on the `microservices` branch and follow the existing upstream integration approach.
- Integrating a new upstream release (merge the tag into `microservices`, test, build, deploy, roll back) follows the runbook [`docker-workspace/docs/stash/upgrade.md`](../docker-workspace/docs/stash/upgrade.md); `../docker-workspace/tools/Test-StashUpgrade.ps1 -Version vX.Y.Z` does the read-only pre-check. Operating and troubleshooting the running fork: [`docker-workspace/docs/stash/fork/`](../docker-workspace/docs/stash/fork/) (`runbook.md` first). The fork's own design docs are in [`docs/architecture/`](docs/architecture/README.md).
- This fork is part of the deployed Stash runtime. Never publish credentials, private media paths, library details, or runtime data in commits or reports.
- Do not create Git tags here; the deployment image version is derived from Git history, and a tag can change the version used by the stack.

## Development and tests

Read [`docs/DEVELOPMENT.md`](docs/DEVELOPMENT.md) before changing build or test workflows. `go.mod` requires Go 1.27.

Run package tests in the Go 1.27 container from this repository root:

```powershell
docker run --rm -v ${PWD}:/src -w /src golang:1.27-alpine go test ./pkg/...
```

Integration tests need the `integration`, `sqlite_stat4`, and `sqlite_math_functions` build tags. Tests under `deploy/python` require Linux Python; use the documented Python 3.12 container workflow. Do not claim those checks passed unless they were run.
