# ndege-aviator-clone

A Betika-inspired betting platform clone with modern stack, focused on the Aviator crash game. Built with Go (Gin), PostgreSQL, React + Vite, and Docker Compose.

## 🟢 Live Demo

**Open your browser at:** `http://localhost:5173`

The platform features:
- User authentication (JWT, bcrypt password hashing, blacklist sessions)
- Account management (wallet, deposits, withdrawals, transaction history)
- Aviator crash game with real-time WebSocket updates
- Leaderboard, recent rounds, live activity feed
- Auto cash-out, bet history, profile editing

---

## 🛠️ Architecture & Tech Stack

### Backend (Go)
- **Framework:** Gin Gonic + middleware (CORS, rate limiting, JWT auth, graceful shutdown)
- **Database:** PostgreSQL with plain SQL migrations applied at startup (`internal/database`)
- **Game Engine:** Deterministic crash-point generation, multiplier curve, auto cash-out, round lifecycle
- **Real-time:** Gorilla WebSocket hub — broadcasts `round:*` events, per-user `game:*` events
- **Build:** Multi-stage Docker (golang:1.26-alpine → alpine:3.20)
- **Port:** 4000 (exposed to the host by Docker Compose)

### Frontend (React + Vite)
- **Framework:** React 18 + React Router 6 + Context API
- **Styling:** CSS modules (via Vite), Google Sans font
- **Build:** Vite → nginx alpine
- **Dev Server:** Vite on port 5173 with proxy to backend (`/api`, `/ws`)
- **Realtime client:** native `WebSocket` wrapper in `client/src/socket.js` (`socket.io-client` is listed in `package.json` but not used by the app)
- **Port:** 5173 (nginx SPA + /api proxy to backend; via Docker Compose)

### DevOps
- **Docker Compose:** 3 services (`ndege_postgres`, `ndege_server`, `ndege_client`)
- **Network:** Custom bridge `ndege_default`
- **Volumes:** PostgreSQL data persisted (`ndege_ndege_pgdata`)
- **Health checks:** Postgres readiness, graceful shutdown (10s timeout)

---

## 📦 Quick Start (Docker Compose)

```bash
# 1. Clone & enter project
git clone <your-repo-url> ndege-aviator-clone
cd ndege-aviator-clone

# 2. Start all services
docker compose up -d

# 3. Wait for Postgres to go healthy, then visit
open http://localhost:5173
```

### Services

| Service | Image | Port | Description |
|---------|-------|------|-------------|
| `ndege_postgres` | postgres:16-alpine | 5433 → 5432 | Database; user `ndege`, password `ndege_secret`, db `ndege` |
| `ndege_server` | ndege-server | 4000 → 4000 | Go backend (auth + game engine + WS hub) |
| `ndege_client` | ndege-client | 5173 → 80 | React SPA served by nginx (proxies `/api`, `/ws` to backend) |

### Environment Variables

All env vars are read from `go-server/.env` and merged with system env. Defaults:

```env
# go-server/.env
PORT=4000
NODE_ENV=development
JWT_SECRET=ndege-dev-secret-change-me-in-production
JWT_EXPIRES_IN=7d
CLIENT_URL=http://localhost:5173
DB_HOST=127.0.0.1
DB_PORT=5433
DB_USER=ndege
DB_PASSWORD=ndege_secret
DB_NAME=ndege
CLIENT_URL=http://localhost:5173
BETTING_MS=8000        # betting phase duration (ms)
RESTART_MS=4000        # auto-new-round delay after crash (ms)
```

### Docker Override

Copy `go-server/.env.example` (if exists) or set vars in your shell/Docker before `docker compose up`. The Go `config.Load()` merges `go-server/.env` first, then `../.env`, so local overrides are easy.

---

## 🔧 Development (without Docker)

### Backend

```bash
cd go-server
go run .      # or: go build -o ndege-server ./main.go && ./ndege-server
```

- Runs on `http://localhost:4000`
- `go test ./...` → runs all 13 integration + crash-point tests
- `go vet ./...` → static check

### Frontend

```bash
cd client
npm install
npm run dev   # Vite dev server on http://localhost:5173
```

- Vite proxies `/api` → `http://localhost:4000` and `/ws` → `ws://localhost:4000`
- `npm run build` → produces `dist/` for Docker

### API Reference

| Method | Path | Auth | Description |
|--------|------|------|-------------|
| `GET` | `/api/health` | public | `{"status":"ok","time":"2026-..."}` |
| `POST` | `/api/auth/register` | public | `{username,email,password}` → KSh 500 bonus |
| `POST` | `/api/auth/login` | public | `{identifier,password}` → JWT token |
| `GET` | `/api/auth/me` | Bearer | Current user profile + balance |
| `POST` | `/api/auth/logout` | Bearer | Revoke token (add to blacklist) |
| `GET` | `/api/account/profile` | Bearer | User profile |
| `PUT` | `/api/account/profile` | Bearer | Update username/phone |
| `POST` | `/api/account/deposit` | Bearer | `{amount}` → +balance (simulated) |
| `POST` | `/api/account/withdraw` | Bearer | `{amount}` → -balance (simulated) |
| `GET` | `/api/account/transactions` | Bearer | Paginated list |
| `GET` | `/api/account/bets` | Bearer | User's bet history |
| `GET` | `/api/account/stats` | Bearer | Total bets, wins, wagered, won |
| `GET` | `/api/game/state` | public | Current round: phase, multiplier, betting ends, history |
| `GET` | `/api/game/history` | public | Last 12 crashed rounds |
| `GET` | `/api/game/leaderboard` | public | Top winners today |
| `POST` | `/api/game/bet` | Bearer | `{amount, autoCashout?}` → bet accepted |
| `POST` | `/api/game/cashout` | Bearer | `{betId}` → cash out at current multiplier |
| `GET` | `/api/game/active-bet` | Bearer | User's active bet (if any) |
| `GET` | `/api/game/stats` | Bearer | Game stats for current user |

> **Auth:** All `/api/account/*` and `/api/game/*` require a Bearer JWT (`Authorization: Bearer <token>`). Login/register are public.

---

## ♟️ WebSocket Events

The game engine broadcasts events via the WS hub. Client should `on(event, fn)` to listen.

| Event | Payload Shape | Description |
|-------|--------------|-------------|
| `game:authenticated` | `{username, activeBet}` | Sent after successful JWT auth ws hand-off |
| `game:error` | `{message}` | Generic error toast |
| `round:betting` | `{roundId, bettingEndsAt, durationMs, history}` | New round starting; enter bets |
| `round:flying` | `{roundId, startedAt}` | Plane took off; multiplier starts rising |
| `round:tick` | `{roundId, multiplier, at}` | Every 80ms; update displayed multiplier |
| `round:crashed` | `{roundId, crashMultiplier, history}` | Plane crashed; settle bets |
| `round:betplaced` | `{username, amount, betId, autoCashout, mine}` | Broadcast when someone places a bet |
| `game:betaccepted` | `{betId, roundId, amount, balance}` | Sent to the bettor only |
| `round:cashout` | `{username, multiplier, payout, automatic}` | Broadcast when someone cashes out |
| `game:cashedout` | `{betId, roundId, multiplier, payout, automatic}` | Sent to the casher-out only |

### Client-side (socket.js)

```js
import { emit, on, connect } from './socket';

// Connect with JWT token
connect();                         // opens ws://127.0.0.1:4000/ws (or VITE_WS_URL)
emit('auth', token);               // authenticates the ws session

on('round:tick', (d) => setMultiplier(d.multiplier));
on('round:crashed', (d) => { setPhase('crashed'); setCrashAt(d.crashMultiplier); });
on('round:betplaced', (d) => setFeed(prev => [...prev, d].slice(0, 6)));
on('game:cashedout', (d) => toast(`Cashed out at ${d.multiplier}x`, 'success'));
```

> **Note:** The socket fallback in `client/src/socket.js` uses `ws://127.0.0.1:4000/ws` — it always targets the Go backend directly, regardless of the frontend port (5173 in dev, 80 in prod/nginx). Set `VITE_WS_URL` env var to override if deploying elsewhere.

---

## 🐳 Docker Compose Full Reference

```yaml
name: ndege           # <-- top-level name overrides container/network/volume prefix

services:
  db:
    image: postgres:16-alpine
    container_name: ndege_postgres
    restart: unless-stopped
    environment:
      POSTGRES_USER: ndege
      POSTGRES_PASSWORD: ndege_secret
      POSTGRES_DB: ndege
    ports: ["5433:5432"]
    volumes: [ndege_pgdata:/var/lib/postgresql/data]
    healthcheck:
      test: ["CMD-SHELL", "pg_isready -U ndege -d ndege"]
      interval: 5s
      timeout: 5s
      retries: 20

  server:
    build:
      context: go-server
      dockerfile: Dockerfile
    container_name: ndege_server
    restart: unless-stopped
    depends_on:
      db:
        condition: service_healthy
    ports: ["4000:4000"]
    environment:
      - PORT=4000
      - NODE_ENV=development
      - JWT_SECRET=ndege-dev-secret-change-me-in-production
      - JWT_EXPIRES_IN=7d
      - DB_HOST=db
      - DB_PORT=5432
      - DB_USER=ndege
      - DB_PASSWORD=ndege_secret
      - DB_NAME=ndege
      - CLIENT_URL=http://localhost:5173
      - MIGRATIONS_DIR=/app/migrations
    volumes: [./go-server/migrations:/app/migrations:ro]

  client:
    build:
      context: ./client
      dockerfile: Dockerfile
    container_name: ndege_client
    restart: unless-stopped
    ports: ["5173:80"]
    environment:
      - VITE_API_URL=http://localhost:4000/api   # optional; app calls /api relatively and nginx proxies it
```

### Migrations

Migrations run **automatically on server startup** (`database.Migrate` in `main.go`) and are idempotent (`CREATE TABLE IF NOT EXISTS`). The Go code tries multiple candidate paths for the migrations directory:

1. `MIGRATIONS_DIR` env var (`/app/migrations` in the server container)
2. `go-server/migrations/` (mounted to `/app/migrations`)
3. relative `./migrations`, `../migrations` and other fallbacks

`migrations/001_init.sql` creates: `users`, `transactions`, `game_rounds`, `bets`, `sessions_blacklist`.

To apply manually instead:

```bash
psql "postgres://ndege:ndege_secret@localhost:5433/ndege" -f go-server/migrations/001_init.sql
```

---

## 🧪 Testing

```bash
cd go-server
go test ./...      # 13 tests (crash-point distributions, engine validation, DB methods)
# Output: ok ndege/internal/game 3.xxxs

go vet ./...       # static check — exits 0 on clean code
```

Test categories (via `internal/game/*_test.go`):
- `TestEngineIntegration_*` — round lifecycle, bet placement, cash-out, auto cash-out validation
- `TestEngineIntegration_DBMethods` — DB atomicity (balance updates, txn recording)
- `TestCrashPointWithinBounds` / `TestCrashPointDistribution` — stochastic crash curve
- `TestMultiplierGrows` — monotonic multiplier over time
- `TestEngineIntegration_PlaceBetValidation` — min/max bet, negative/zero guards

---

## 📁 Project Structure

```
.
├── docker-compose.yml       # 3-service stack (db, server, client)
├── go-server/
│   ├── main.go              # Gin server + routes + WS hub startup
│   ├── go.mod               # module ndege, Go 1.26
│   ├── internal/
│   │   ├── config/config.go # env loading
│   │   ├── database/database.go # Connect + migrate + path fallback
│   │   ├── ws/hub.go        # Gorilla WebSocket broadcast + auth middleware
│   │   ├── game/engine.go   # Core game logic, multiplier curve, round mgmt
│   │   └── ... (auth, handlers, models)
│   ├── migrations/001_init.sql
│   ├── Dockerfile           # multi-stage golang → alpine
│   └── .env                 # dev overrides
├── client/
│   ├── package.json         # ndege-client, react 18, socket.io-client
│   ├── vite.config.js       # Vite + proxy /api → 4000, /ws → 4000
│   ├── src/
│   │   ├── App.jsx          # Routes: / → /aviator, /login, /register, /account, /aviator
│   │   ├── pages/Aviator.jsx  # Main game UI + plane physics + SVG rendering
│   │   ├── styles/          # theme.css + aviator.css (Google Sans, dark theme)
│   │   ├── context/AppContext.jsx  # auth state, token persistence, refresh
│   │   ├── api.js           # fetch wrapper with Bearer token auto-attach
│   │   ├── socket.js        # WS connect/emit/on with 127.0.0.1:4000 fallback
│   │   ├── components/      # Header, Footer, Toasts, etc.
│   │   └── pages/           # Home, Aviator, Account, Login, Register
│   ├── Dockerfile           # node → vite → nginx with custom nginx.conf proxy
│   └── nginx.conf           # proxies /api & /ws to backend; SPA try_files fallback
├── package.json             # root: concurrently + npm scripts
└── README.md                # ← you are here
```

---

## 🛠️ Available Scripts (root `package.json`)

| Script | Description |
|--------|-------------|
| `npm run server` | `go -C go-server run .` (starts Go backend on 4000) |
| `npm run client` | `npm --prefix client run dev` (Vite dev on 5173) |
| `npm run dev` | `concurrently -n server,client -c blue,green "npm:dev:server" "npm:dev:client"` (both at once) |
| `npm run build` | `npm --prefix client run build` (React → static for Docker) |
| `npm run test` | `go -C go-server test ./...` (all 13 tests) |

---

## ⚠️ Known / Edge Cases

- **Stray Vite dev server:** If you previously ran `npm run dev` inside `client/`, a `node` process may bind to `[::1]:5173`, shadowing the Docker nginx container. Kill it (`kill <pid>`) and `docker compose up -d` to reset.
- **Port 4000 conflict:** The native `betika-server.exe` from earlier runs may still occupy port 4000. Ensure Docker Compose is the sole user of that port, or kill the native process first.
- **JWT secret:** Change `ndege-dev-secret-change-me-in-production` before any production deployment. The env var `JWT_SECRET` must match on client and server.
- **Rate limiting:** 10 requests/second per IP, burst 20. Triggered `429 Too Many Requests` if exceeded.
- **Welcome bonus:** New accounts receive KSh 500 credited instantly (recorded as a `bonus` transaction type).
- **Withdrawal/deposit:** Simulated — no real M-Pesa integration; records transactions in DB with `reference` field.
- **WebSocket reconnect:** Client (`socket.js`) implements exponential backoff (1.5s) and queue-then-flush semantics.

---

## 🙏 Credits & Trademark Notice

- **Ndege** = Swahili for "bird" / "plane" — chosen to avoid the "Betika" trademark while keeping the Aviator theme.
- This is a **demo clone for educational purposes**. No affiliation with the real Betika Kenya.
- Aviator game logic is a provably-fair crash simulator; the crash point is deterministic per round seeded at round creation.
- Google Sans font loaded from `fonts.googleapis.com`.

---

## 📬 Need Help?

- Open an issue on GitHub.
- Check `go-server/internal/` for package-internal notes.
- Review `client/src/socket.js` for WS connection logic.
- `docker compose logs -f <service>` for real-time service debugging.

Happy flying! ✈️