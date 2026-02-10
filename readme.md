# Typing In Progress (Real‑Time Engine)

A small real‑time messaging experience built with **Go + WebSockets** and a **vanilla JS** SPA UI.

The project’s goal (per the subject) is a **“typing in progress”** engine: when User A starts typing to User B, User B should instantly see a smooth typing indicator with **A’s name**, and it should disappear shortly after A stops typing.

> Note: This repository already has a WebSocket hub used for **presence (online/offline)** and **direct messages**. The typing indicator can be implemented on top of the same `/ws` connection.

## Features

- WebSocket connection at `/ws` (authenticated via session cookie)
- Realtime **presence** broadcast (`online` / `offline`)
- Realtime **direct messages** (`dm_message`)
- Realtime **typing indicator** (`typing`) with smooth animated dots
- SQLite persistence (`forum.db`)
- SPA frontend served by the Go server (static `index.html`, `style.css`, `js/*`)

## Tech

- Go (see `go.mod`)
- Gorilla WebSocket
- SQLite3 (`github.com/mattn/go-sqlite3` — requires CGO)
- bcrypt (password hashing)
- UUID (session token generation)

## Run locally

### Prerequisites

- Go installed (version per `go.mod`)
- macOS: Xcode Command Line Tools for CGO/SQLite (`xcode-select --install`)

### Start the server

From the project root:

- `go run .`

Alternative entrypoint:

- `go run ./cmd`

The server prints the URL on startup (default: `http://localhost:8081`).

### Open the app

- Visit `http://localhost:8081`
- Register and log in
- Open the chat drawer and start a DM

## API overview

Authentication is cookie-based (`Session_Token`).

- `POST /api/register`
- `POST /api/login`
- `POST /api/logout`
- `GET  /api/session`
- `GET  /api/users`

Direct messages:

- `GET  /api/dm/users` (sorted by last DM + online flag)
- `GET  /api/dm/history?userId=<id>&beforeId=<optional>` (pagination)
- `POST /api/dm/send` body: `{ "userId": <receiverId>, "content": "..." }`

WebSocket:

- `GET /ws`

## WebSocket events (current)

The server broadcasts JSON messages.

### Presence

```json
{ "type": "presence", "userId": 42, "online": true }
```

### Direct message

```json
{
  "type": "dm_message",
  "toUserId": 7,
  "fromUserId": 42,
  "dm": { "id": 123, "senderId": 42, "receiverId": 7, "content": "hi" }
}
```

### Typing indicator

Sent from the browser to the server (and forwarded to the other user):

```json
{ "type": "typing", "toUserId": 7, "isTyping": true }
```

Forwarded from the server to the receiver:

```json
{ "type": "typing", "toUserId": 7, "fromUserId": 42, "fromNick": "alice", "isTyping": true }
```

## Typing indicator behavior

The typing indicator follows the subject requirements:

- A WebSocket connection shared by both users
- A smooth, subtle animation (no jank)
- The *name* of the user typing
- Auto-hide when typing stops (often with a short delay for UX)

Implementation details:

- The sender emits `typing` events from the DM textarea (throttled) and stops on blur/idle.
- The receiver shows “@name is typing” with an animated 3-dot indicator, auto-hiding shortly after typing stops.

## Data storage

The app creates/uses a local SQLite file:

- `forum.db`

Tables are created automatically on startup (users, sessions, posts, comments, reactions, direct_messages).

## Troubleshooting

- **SQLite build errors**: `github.com/mattn/go-sqlite3` needs CGO. On macOS install CLT: `xcode-select --install`.
- **Go version/toolchain issues**: if your Go toolchain can’t satisfy the version in `go.mod`, either install a compatible Go version or update the `go` directive.
- **WebSocket connects but no data**: `/ws` requires a valid session cookie; log in first.

## Folder structure (high level)

- `server/` HTTP routing + SPA static hosting
- `api/` HTTP handlers + WebSocket hub
- `db/` SQLite schema + queries
- `js/` frontend SPA + DM service/UI
- `index.html`, `style.css` UI entrypoint + styles
