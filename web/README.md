# Journey

Run `npm ci` and `npm run dev` from this directory, then open
[localhost:3000](http://localhost:3000).

Vite proxies API requests to `http://127.0.0.1:8080` by default.
Set `TASK_API_URL` to use a different API origin.

Use Edit to change a task, move it between lists or manage subtasks.
Search runs on Enter or Search. Refresh picks up changes from other users.

## Checks

```sh
npm run format:check
npm run lint
npx tsc --noEmit
npm test -- --run
npm run build
npm run serve
```

The Solid client uses same-origin requests under `/api/`. Vite proxies them
during development and preview. The Docker image serves `dist/client` with
Caddy and forwards requests to `TASK_API_URL`, stripping the prefix. This
variable is required at container startup. Use an API origin reachable from
the container, without a trailing slash. The container
listens on `PORT` (8080 by default).

Run `npm run format` to apply Oxfmt formatting and `npm run lint:fix` to apply Oxlint fixes.
