# Support Bot Admin Dashboard

Next.js/TypeScript dashboard for the Go Admin API.

## Setup

```powershell
npm install
Copy-Item .env.example .env.local
npm run dev
```

Open `http://localhost:3000`.

## Run with Docker Compose

From the repository root, build and start the dashboard with the API and its dependencies:

```powershell
docker compose up -d --build frontend
```

Open `http://localhost:3000`. The frontend container serves the production Next.js build and sends browser API requests to `http://localhost:8080`. Stop a local `npm run dev` server first if it already occupies port 3000. To use a different dashboard port, set `DASHBOARD_PORT`; also add that dashboard origin to `ADMIN_ALLOWED_ORIGINS` in the backend environment.

## Environment

```dotenv
NEXT_PUBLIC_API_BASE_URL=http://localhost:8080
```

Do not put PASETO signing keys or server secrets in `NEXT_PUBLIC_*` variables.

## Authentication

The dashboard submits username and password to `POST /v1/auth/login`. The backend sets an HttpOnly PASETO session cookie and `/v1/auth/me` restores the session on refresh. Protected routes wait for `/me` before rendering. Logout calls `POST /v1/auth/logout` and clears the cookie.

The dashboard does not store the PASETO token or signing secret in browser storage.

## Backend routes consumed

- `GET/POST/PATCH/DELETE /v1/admin/bots`
- `GET/PUT /v1/admin/bots/{botId}/config`
- `GET/POST/DELETE /v1/admin/bots/{botId}/documents`
- `GET/POST/DELETE /v1/admin/bots/{botId}/api-keys`
- `GET /v1/admin/bots/{botId}/conversations`
- `GET /v1/admin/bots/{botId}/conversations/{conversationId}`

## Document limitation

The current backend registers PDF, Markdown, and TXT uploads as `pending`. The extraction worker is not implemented, so documents do not currently transition to `ready` through the dashboard. Do not treat a successful upload as confirmation of successful indexing.

## Verification

```powershell
npm run lint
npm run typecheck
npm test
npm run build
```

Vitest API tests are provided, but the local Windows Application Control policy currently blocks the native Rollup binary used by Vitest.
