# evil club infra

The evilclub.org stack: one small container per app, all behind Caddy and a Cloudflare tunnel. This repo holds only the wiring and the backups; every app has its own repo, and compose builds each one straight from GitHub.

```
internet ─► cloudflare tunnel ─► caddy ─┬─ /login, /me, /welcome, /admin/members ─► auth
                                        ├─ /events/<name>/                          ─► ev-<name>  (one per event)
                                        ├─ /quests/<name>/                          ─► ev-<name>  (a quest with its own app)
                                        ├─ /tools/<name>/                           ─► tool-<name> (the kit's docs, and later the timer)
                                        └─ everything else                          ─► site
             backup: every app's database, hourly, into ./backups
```

| repo | what |
|---|---|
| [infra](https://github.com/evilclub-org/infra) (this one) | `docker-compose.yml`, `caddy/Caddyfile`, `backup/` |
| [auth](https://github.com/evilclub-org/auth) | accounts, login links, sessions |
| [site](https://github.com/evilclub-org/site) | homepage, events, members, portfolios, the evil ring, admin |
| [ev-input](https://github.com/evilclub-org/ev-input) | the input gallery, archived |
| [ev-website](https://github.com/evilclub-org/ev-website) | the winter-break website event: members' personal sites |
| [kit](https://github.com/evilclub-org/kit) | the shared look and helpers every app is built on |

## How a request flows

On every app request Caddy first asks auth who the visitor is (`forward_auth`). Auth answers with `X-Evil-Handle` and `X-Evil-Role`, or with nothing for a stranger. Caddy removes any copies of those headers the browser sent, and the session cookie and `Authorization` header never reach an app. Apps never handle logins.

The visitor's address comes from Cloudflare's `CF-Connecting-IP`, trusted only from the Docker network (where cloudflared is), so auth's rate limits see real people, not the tunnel.

Caddy answers 404 from outside for the apps' internal calls (`/_auth/*`, `/_site/*`, `/_event/*`), and redirects links from the old site (`/input-gallery…`, `/become-evil/welcome`).

## Run it

**On norway** (see [CUTOVER.md](CUTOVER.md) for the first time):

```bash
cp .env.example .env && chmod 600 .env        # then fill it in
docker compose --profile tunnel up -d --build
```

**On a Mac**, building from the app folders next to this one, without the tunnel:

```bash
SITE_URL=http://localhost:8080 DEMO=1 docker compose -f docker-compose.yml -f compose.local.yml up -d --build
```

Only one machine may run the tunnel: two connectors with one token split the traffic.

**Updating an app** after pushing it to GitHub: `docker compose up -d --build <service>`.

## Settings (.env)

| setting | for | what |
|---|---|---|
| `TUNNEL_TOKEN` | tunnel | the Cloudflare tunnel; its public hostname points at `http://app:8080` (Caddy) |
| `SITE_URL` | auth, site | `https://evilclub.org` |
| `SMTP_USER`, `SMTP_PASS`, `MAIL_FROM` | auth | the mailbox login links come from |
| `ADMIN_EMAILS` | auth | always admins |
| `INTERNAL_KEY` | auth, site | how they prove themselves to each other; `openssl rand -hex 32` |
| `NTFY_TOPIC` | site | admin alerts |
| `EVENT_KEY_<NAME>` | ev-&lt;name&gt; | from site's admin → events, shown once |
| `BACKUP_EVERY`, `BACKUP_KEEP` | backup | default `1h` and `48` |
| `DEMO` | auth | `1` = no email. Never on norway |

Every other setting lives in the apps themselves (site's admin → settings). Each app gets only its own variables, never the whole file.

## Adding an event

1. In site's admin → events, add it with the container `ev-<name>:8080`. Keep the key it shows once as `EVENT_KEY_<NAME>` in `.env`.
2. Copy the `ev-input` block in `docker-compose.yml`, and add `import event <name>` to the Caddyfile (for a quest with its own app, like `website`: `import quest <name>`, and `BASE_PATH: /quests/<name>`).
3. `docker compose up -d --build ev-<name>` and `docker compose exec caddy caddy reload --config /etc/caddy/Caddyfile`.

## Data and backups

```
data/auth/       auth.db               every account
data/site/       site.db, settings.json
data/ev-<name>/  the event's own files
backups/         YYYYMMDD-HHMMSS (UTC)/<app>/…, hourly, the last 48
```

`data/` and `backups/` belong to user 65534 (the apps run as nobody). The backup container copies every `*.db` with `VACUUM INTO` (consistent while the apps write) and every `*.json`. A round only gets its timestamped name once it's complete, and the container reports unhealthy if the newest round is older than two intervals, which norway's self-check notices. To restore: stop the app, copy its files back from a round into `data/<app>/`, start it.

Take a copy off the machine now and then: `backups/` is on the same disk.

## Files

```
docker-compose.yml   every service; apps build from GitHub
compose.local.yml    on a Mac: build from the sibling folders instead
caddy/Caddyfile      routing, identity headers, redirects from the old site
backup/              the backup container (Go, SQLite's VACUUM INTO)
CUTOVER.md           moving norway from the old site to this
.env.example         every setting, blank
```
