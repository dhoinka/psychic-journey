# psychic-journey

Journey is a shared task manager with lists, subtasks, due dates, search and
a shared Trash. The [SolidJS frontend](./web/README.md) calls a [Go API](./api/)
backed by Firestore.

**Access:** Anyone with API access can edit tasks and permanently empty
Trash. The application does not authenticate users.

## Run locally

Use Go 1.27 and Node.js 26 with npm to match CI. Start each service in a
separate terminal from the repository root.

### API

Set `GCP_PROJECT_ID` in your environment or in an `api/.env` file.
Use Google Cloud application default credentials with access to Firestore, or
set `FIRESTORE_EMULATOR_HOST` to a running Firestore emulator.

```bash
cd api
go run ./cmd/psychic-journey
```

Check that the API is running with `curl -i http://localhost:8080/healthz`.
A `204` confirms liveness, not Firestore connectivity.

### Frontend

```sh
cd web
npm ci
npm run dev
```

Open [localhost:3000](http://localhost:3000). Vite proxies `/api/` to
`http://127.0.0.1:8080` by default. Set `TASK_API_URL` to change the API origin.

## API

| Method | Path | Behavior |
| --- | --- | --- |
| GET | `/` | Return the service name. |
| POST | `/tasks` | Create a task; returns `201`. |
| GET | `/tasks` | Legacy array of all non-deleted tasks, including archived lists. |
| GET | `/tasks?limit=50` | [Task page](#task-pages) with counts and a continuation cursor. |
| GET | `/tasks/:id` | Read a task; returns `200` or `404`. |
| PUT | `/tasks/:id` | Replace the title and completion state and optionally change the due date; returns `200` or `404`. |
| DELETE | `/tasks/:id` | Move a task to Trash. Returns `204` even if already absent. |
| GET | `/tasks?trash=true` | Page through deleted tasks, including those from archived lists. |
| DELETE | `/tasks/:id/permanent` | Permanently remove a task and its subtasks from Trash only. Returns `204` even if absent. |
| DELETE | `/tasks/trash` | Permanently empty shared Trash across all pages and filters. Returns `204`. |
| POST | `/tasks/:id/restore` | Restore a deleted task to its original list. Returns `204` or `404` if absent from Trash. |
| POST | `/tasks/:id/subtasks` | Append a subtask and return the updated task with `201`. |
| PATCH | `/tasks/:id/subtasks/:subtaskId` | Rename or toggle a subtask and return the updated task with `200`. |
| DELETE | `/tasks/:id/subtasks/:subtaskId` | Remove a subtask and return the updated task with `200`. |
| GET | `/lists` | List shared task lists; returns `200`. |
| POST | `/lists` | Create a list from a nonblank `name`; returns `201`. |
| PATCH | `/lists/:id` | Rename, archive, or restore a list; returns `204` or `404`. |
| GET | `/healthz` | Check process liveness; returns `204` without querying Firestore. |

```bash
curl -X POST http://localhost:8080/tasks \
  -H 'content-type: application/json' \
  -d '{"title":"Buy milk"}'
```

A task has an `id` (server-generated UUID), a nonblank `title`, a boolean
`completed`, and an optional `due_date` as a calendar date in `YYYY-MM-DD` format.
New tasks default to incomplete. Updates require both `title` and `completed`.
Omitting `due_date` on update preserves the current date. Send an empty string
to clear it. Invalid IDs and request bodies return `400`.

Tasks include a `list_id`. Create a task with a list ID to add it there, or
omit the ID to leave it unassigned. On update, send a different list ID to move
the task, an empty string to remove its list, or omit it to preserve its list.
An empty `list_id` in a response means the task is unassigned. `GET /tasks`
returns all non-deleted tasks, whether assigned or not.

`PATCH /lists/:id` accepts `name` and/or `archived`. Omitted fields are left
unchanged. Set `archived` to `false` to restore a list. Archiving does not
delete or move tasks; the API still returns archived lists and their tasks.

Each task is its own document at `tasks/{id}`, so updating one task doesn't
rewrite the entire list. An empty list returns `[]`.

### Task pages

Use `GET /tasks?limit=50` to fetch the first page. Any supported query
parameter selects the paginated response. An empty view returns

```json
{"tasks": [], "next_cursor": "", "total": 0, "completed": 0}
```

Tasks sort by ascending calendar date, undated last, then by ID. To continue,
pass the opaque `next_cursor` as `cursor` with the same filters. An empty
cursor in the response ends the sequence. Start over when changing filters.
Pages reflect live data, so refresh to pick up concurrent edits.

| Parameter | Meaning |
| --- | --- |
| `cursor` | Continuation token from the previous page |
| `trash=true` | Deleted tasks only, including those from archived lists |
| `limit` | 1–100 tasks, default 50 |
| `list_id` | One list UUID, including an archived list if explicitly selected |
| `scheduled=true` | Only tasks with a due date |
| `due_before` | Inclusive upper bound in YYYY-MM-DD format |
| `completed` | `true` for completed tasks or `false` for open tasks |
| `q` | Case-insensitive substring of the task title |

Outside Trash, pages exclude archived lists by default. Both counts cover the full matching
view before applying the completion filter or cursor. Invalid or repeated
parameters return HTTP 400.

### Firestore rollout

Apply the composite indexes through the deployment repository's core Terraform
stack. The runtime deployment does not manage those indexes.
Once all API writers maintain `sort_date`, run the following once from
`api/` with the intended project and application default credentials.

```sh
GCP_PROJECT_ID=your-project-id go run ./cmd/backfill-task-sort
```

The command updates missing or stale sort keys and can be rerun after a
concurrent edit. Until the keys and indexes are available, the API scans
selected fields to keep older tasks visible. Substring searches also require
this scan. These paths can still incur reads across the collection, though
only the requested page is sent to the browser.

### Subtasks

Each task includes an ordered `subtasks` array. Existing documents without
subtasks return `[]` and need no migration. Subtasks share their parent's
list and due date. They have no children of their own. Deleting the parent
moves the entire checklist with it to shared Trash, where it stays until restored or permanently deleted.
Anyone with API access can permanently delete shared Trash. The web app asks
for confirmation. Emptying Trash commits in batches of 100, so a failed
request may leave some tasks deleted. Refresh before retrying.

For example, send `{"title":"Outline"}` to `POST /tasks/:id/subtasks`.
The server trims the title, assigns a UUID and returns the parent task.

```json
{
  "id": "41a6f938-7838-4fed-8ee8-e059f52aab38",
  "list_id": "",
  "title": "Presentation",
  "completed": false,
  "subtasks": [
    {
      "id": "140db36c-0fbe-41a8-8081-d56b18f0b313",
      "title": "Outline",
      "completed": false
    }
  ],
  "created_at": "2026-12-11T09:00:00Z",
  "updated_at": "2026-12-11T09:03:00Z"
}
```

Use `PATCH /tasks/:id/subtasks/:subtaskId` with `{"completed":true}`,
`{"title":"Revise outline"}` or both fields. Invalid UUIDs, blank titles
and empty patches return `400`. Missing parents or subtasks return `404`.

The UI counts completed steps out of the total. Firestore transactions
update the parent and its steps together.

- Completing a parent checks every step. Reopening it keeps those checks,
  so an open task can still show full progress.
- Adding or reopening a step reopens the parent. Completing the last
  open step completes the parent.
- Removing a step completes the parent if all remaining steps are done.
  Removing the final step preserves the parent's current state.
- Renaming a step leaves completion unchanged.

## Measure read throughput

With the API running against a local emulator or a dedicated test database,
run [max-rps.js](./api/scripts/max-rps.js) with k6 from the repository root:

```bash
k6 run -e BASE_URL=http://localhost:8080 -e RATES=10,25,50,100,150 api/scripts/max-rps.js
```

Each step holds a fixed request rate for 30 seconds. By default the script
creates one temporary task, measures `GET /tasks/:id`, then moves that
task to Trash. Set `-e WORKLOAD=list` to measure `GET /tasks` without creating a task;
list throughput depends on how many tasks are stored.

The summary reports the highest tested rate with at least 99% of scheduled
requests recorded, p95 latency at or below 500 ms, less than 1% failed requests,
and zero dropped iterations. k6 exits nonzero if any step fails, even if lower
steps passed. Use closer rates around the first failure and a longer
`-e STEP_SECONDS=120` to confirm sustained throughput. Adjust the latency
target with `-e MAX_P95_MS=500`. Dropped iterations mean k6 couldn't maintain the
requested rate; check generator capacity and raise `-e MAX_VUS=200` if needed
before drawing conclusions about the service's limit.

## Quality checks

From the repository root:

```bash
cd api
go test ./... -v
go vet ./...
go build ./cmd/psychic-journey
```

For the frontend, start from the repository root in a fresh shell:

```sh
cd web
npm ci
npm run lint
npm run format:check
npx tsc --noEmit
npm test -- --run
npm run build
```

## Publishing and deployment

[Pull request checks](.github/workflows/pr.yml) run Go tests for PRs targeting `main`.
They also check frontend linting, formatting, and types before running tests
and building the frontend. The [publish workflow](.github/workflows/release.yml)
runs those checks plus Go vet and build on pushes to `main` and manual runs.
Only runs on `main` publish images, and only after both check jobs pass.
Both images support `linux/amd64` and `linux/arm64` under the commit SHA and `latest` tags.

The workflow uses GitHub’s built-in `GITHUB_TOKEN` to publish
`ghcr.io/dhoinka/psychic-journey-api` and `ghcr.io/dhoinka/psychic-journey-web`.
No Google Cloud credentials are needed to publish.

After both pushes succeed, cleanup keeps the three newest tagged images per
package and removes unused untagged images. Each multi-platform image counts
once. For deletion, grant this repository **Admin** under **Manage Actions
access** in both GHCR packages' settings.

Terraform and the manual Cloud Run workflow live in a separate deployment
repository. The web container requires `TASK_API_URL` at runtime.

## Licence

[MIT](./LICENCE)
