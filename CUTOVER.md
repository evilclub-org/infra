# Cutover: the Mac's stack moves to norway

The stack on the Mac (`infra/`, http://localhost:8080) is the real one: its `data/` holds the accounts, profiles, events, site text and the input archive. Norway gets that folder as it is, then the old site's sign-ups and gallery accounts are imported on top, after the old site stops taking new ones.

The new stack takes the old folder and project name (`/root/Developer/evilclub`, project `evilclub`), so norway's self-check keeps working unchanged. Caddy answers as `app`, so the tunnel's Cloudflare hostname (`http://app:8080`) and its token don't change. The old folder stays next to it as the rollback.

Downtime: about 10 minutes.

## 1. On the Mac: stop the stack and pack its data

```bash
cd ~/Documents/evilclub/infra
docker compose -f docker-compose.yml -f compose.local.yml stop      # databases at rest
tar -czf /tmp/evilclub-data.tgz data
```

From here on the Mac's stack stays stopped: starting it again would split the data in two.

## 2. On norway: stop the old site and keep it whole

```bash
cd /root/Developer/evilclub && docker compose --profile tunnel down    # volumes stay
cd /root/Developer && mv evilclub evilclub-old
install -d -m 700 /root/Developer/umarbek/backups
tar -C /root/Developer -czf /root/Developer/umarbek/backups/evilclub-old-$(date +%Y%m%d-%H%M%S).tar.gz evilclub-old \
    -C /var/lib/docker/volumes evilclub_gallery-data
```

## 3. The new stack, with the Mac's data

```bash
git clone https://github.com/evilclub-org/infra.git /root/Developer/evilclub
scp /tmp/evilclub-data.tgz root@norway:/root/Developer/evilclub/      # from the Mac
cd /root/Developer/evilclub && tar -xzf evilclub-data.tgz && rm evilclub-data.tgz
```

`.env` is the Mac's (tunnel token, SMTP, internal key, the input event's key), plus who the admins are. DEMO stays unset, so login links go by email. Copied over stdin, never printed:

```bash
(cat infra/.env; printf 'ADMIN_EMAILS=umarbek@evilclub.org\n') | ssh root@norway 'umask 077; cat > /root/Developer/evilclub/.env'   # from the Mac
sed 's/=.*//' .env     # names only
```

The old files the imports need (copies; the originals stay in `evilclub-old`):

```bash
mkdir -p data/auth/old data/site/old backups
cp ../evilclub-old/data/submissions.jsonl data/auth/old/ && cp ../evilclub-old/data/submissions.jsonl data/site/old/
cp /var/lib/docker/volumes/evilclub_gallery-data/_data/gallery.db data/auth/old/
chown -R 65534:65534 data backups && chmod 700 data/* backups
```

## 4. Build, import, go live

```bash
docker compose up -d --build             # everything but the tunnel
docker compose run --rm auth import /data/old/submissions.jsonl /data/old/gallery.db   # skips emails already here
docker compose run --rm site import /data/old/submissions.jsonl                         # answers wait for their owners
docker compose ps                        # all healthy
docker compose --profile tunnel up -d    # live
rm -r data/auth/old data/site/old        # the copies hold everyone's emails
```

The input archive is already in `data/ev-input/input.db`: don't import it again.

## 5. Check over HTTPS

- `/`, `/events`, `/members`, `/events/input/`, `/login` load; an old `/input-gallery` link lands on `/events/input/`.
- A real login email arrives, and admin → activity shows the login.
- `docker compose ps`: every service healthy; after an hour `ls backups` has a round.
- `journalctl -t evilclub-selfcheck -n 5` on norway and `journalctl -t evilclub-watch -n 5` on delft are quiet.

Then in admin → settings: the ntfy topic for admin alerts, and how many stickers are in the box.

## Rollback

```bash
cd /root/Developer/evilclub && docker compose --profile tunnel down
cd /root/Developer && mv evilclub evilclub-new && mv evilclub-old evilclub
cd evilclub && docker compose --profile tunnel up -d
```

The old gallery volume is never touched. Anything done on the new site in between is only in `evilclub-new/data`.

## Afterwards

When the new site has run well for a couple of weeks: delete `evilclub-old`, the tarball, and the old `evilclub_gallery-data` volume. They hold every old email.
