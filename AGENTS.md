# AGENTS.md

Instructions for coding agents working in the **psychic-journey** repository.

## Layout

- `api/` contains the Go module, Echo v5 HTTP server, Firestore persistence,
  Dockerfile, and API test scripts.
- `web/` contains the SolidJS frontend. See [web/AGENTS.md](./web/AGENTS.md)
  for Solid 2 conventions and [web/README.md](./web/README.md) for checks.
  Use Node.js 26 and npm as in CI. Vite and Caddy strip the browser’s
  `/api` prefix before forwarding requests to the Go server.
- A separate deployment repository owns the core GCP and
  Cloud Run Terraform stacks.
- [pr-tests.yml](./.github/workflows/pr-tests.yml) runs pull request checks.
  [publish-images.yml](./.github/workflows/publish-images.yml) builds and pushes
  the API and frontend images to GHCR only on `main` after both check jobs
  pass. It tags each image with the commit SHA and `latest`; it does not deploy.
- [Dependabot](.github/dependabot.yml) tracks Go, npm, both Dockerfiles and
  GitHub Actions. Terraform dependencies belong in the deployment repository.

## Backend

The API serves shared task lists without application-level authentication.
Tasks use server-generated UUIDs and are stored as individual Firestore
documents. See the [README](./README.md) for the routes and request shapes.

Run Go commands from `api/`. The server listens on port 8080 and loads
`api/.env` when run from that directory. Set `GCP_PROJECT_ID` and use
Google Cloud application default credentials or a Firestore emulator.

Before committing Go changes, run from `api/`:

```sh
gofmt -w .
go test ./... -v
go vet ./...
go build ./cmd/psychic-journey
```

Run `go mod tidy` when dependencies change. The root Taskfile also exposes
backend build, run, and check tasks.

Use a disposable emulator for destructive checks. Deleting a task moves
it to shared Trash; emptying Trash permanently removes all deleted tasks.
Preserve the legacy `GET /tasks` array alongside the paginated response
returned when filters or pagination parameters are present.

## Go conventions

- Group imports as standard library, third-party, then internal.
- Name interfaces by capability and inject dependencies through constructors.
- Use `echo.NewHTTPError` and `net/http` status constants in handlers.
- Log internal failures with `slog` without exposing storage details.
- Preserve Firestore status errors so handlers can distinguish `NotFound`
  and other status codes.
- Keep handlers small, avoid global mutable state, and use `any` in new code.
- Keep external services behind interfaces so unit tests do not require
  network access.
- Use Echo's `echotest.ContextConfig` and the existing function-field mocks
  in handler tests. Test explicit false values in request DTOs with pointer
  booleans. Assert collection names and document IDs in storage calls.

## Commits

Use Conventional Commits: `<type>(<scope>): <summary>`. Use present tense
and keep the summary under 72 characters.

Use the existing Git identity. Preserve human attribution and do not add
AI authors, co-authors, signatures or generation notices.
