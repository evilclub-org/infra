# Cutover: norway from the old site to this stack

The old site runs from `/root/Developer/evilclub` (project `evilclub`: site, gallery, caddy, backup, tunnel). The new stack takes the same folder and project name, so norway's self-check (`evilclub-selfcheck`, which `cd`s there and watches project `evilclub`) keeps working unchanged. The old folder stays next to it as the rollback.

Downtime: about 10 minutes, during the winter break. The tunnel, its token and the Cloudflare hostname (`http://app:8080`) don't change.

## Before

- The apps are public on GitHub: auth, site, ev-input, infra.
- Tailscale is up on the Mac (`ssh root@norway` works).

## 1. Stop the old site and keep it whole

```bash
cd /root/Developer/evilclub && docker compose --profile tunnel down    # volumes stay
cd /root/Developer && mv evilclub evilclub-old
install -d -m 700 /root/Developer/umarbek/backups
tar -C /root/Developer -czf /root/Developer/umarbek/backups/evilclub-old-$(date +%Y%m%d-%H%M%S).tar.gz evilclub-old \
    -C /var/lib/docker/volumes evilclub_gallery-data
```

## 2. Get the new stack

```bash
git clone https://github.com/evilclub-org/infra.git /root/Developer/evilclub
cd /root/Developer/evilclub
```

`.env`, from the old one, without anything printed:

```bash
umask 077
grep -E '^(TUNNEL_TOKEN|SMTP_USER|SMTP_PASS|ADMIN_EMAILS)=' ../evilclub-old/.env > .env
printf 'SITE_URL=https://evilclub.org\nINTERNAL_KEY=%s\n' "$(openssl rand -hex 32)" >> .env
chmod 600 .env && sed 's/=.*//' .env    # names only
```

Data folders, and the old files the imports need (copies; the originals stay in `evilclub-old`):

```bash
mkdir -p data/auth/old data/site/old data/ev-input backups
cp ../evilclub-old/data/submissions.jsonl data/auth/old/ && cp ../evilclub-old/data/submissions.jsonl data/site/old/
cp /var/lib/docker/volumes/evilclub_gallery-data/_data/gallery.db data/auth/old/ && cp data/auth/old/gallery.db data/ev-input/
chown -R 65534:65534 data backups && chmod 700 data/* backups
```

## 3. Build, import, start

```bash
docker compose up -d --build             # everything but the tunnel
docker compose run --rm auth import /data/old/submissions.jsonl /data/old/gallery.db
docker compose run --rm site import /data/old/submissions.jsonl
docker compose run --rm ev-input import /data/gallery.db
docker compose ps                        # all healthy
docker compose --profile tunnel up -d    # live
```

Then remove the copies, which hold everyone's emails (the originals stay in `evilclub-old` and the tarball):

```bash
rm -r data/auth/old data/site/old && rm data/ev-input/gallery.db
```

## 4. In the browser

1. https://evilclub.org/login with an `ADMIN_EMAILS` address: the link arrives, pick a handle.
2. Admin → events: add **input** (event, its real dates, container `ev-input:8080`). Copy the key shown once.
3. On norway: `printf 'EVENT_KEY_INPUT=%s\n' '<key>' >> .env` (with a space before the command, so the shell doesn't keep it), then `docker compose up -d ev-input`.
4. Admin → settings: the ntfy topic for admin alerts, and how many stickers are in the box.
5. Add the quests and the next event.

## 5. Check over HTTPS

- `/`, `/events`, `/members`, `/events/input/`, `/login` load; an old `/input-gallery` link lands on `/events/input/`.
- Logging in works, and site's admin → activity shows it.
- `docker compose ps`: every service healthy; `ls backups` has a round.
- `journalctl -t evilclub-selfcheck -n 5` on norway and `journalctl -t evilclub-watch -n 5` on delft are quiet. Both still check `/input-gallery/healthz`; it now redirects to the archive, which they follow, so they need no change.

## Rollback

```bash
cd /root/Developer/evilclub && docker compose --profile tunnel down
cd /root/Developer && mv evilclub evilclub-new && mv evilclub-old evilclub
cd evilclub && docker compose --profile tunnel up -d
```

The old gallery volume was never touched. Anyone who joined the new site in between is only in `evilclub-new/data`.

## Afterwards

When the new site has run well for a couple of weeks: delete `evilclub-old`, the tarball, and the old `evilclub_gallery-data` volume. They hold every old email.
