# Deployment

Live at https://pitch.sudhanshu-dev.in (server 45.74.156.59, repo at `/root/cricket-card-game`).

## Flow
- Work on `dev`. Every push to `dev` (and every PR into `main`) runs CI: `go vet`, `go test`, web lint and
  build, and the deploy script's tests. A PR also checks that both images build.
- Merge `dev` into `main` and push. CI runs again, builds the API and web images and publishes them, then the
  **deploy** job SSHes to the server, which downloads and starts them.

The server never builds anything: it has under 1 GB of memory and a small disk, and building there filled the
disk and slowed the live site.

## How the deploy works
- Images are `ghcr.io/shekhar8352/cricket-card-game-api` and `-web`, tagged with the full commit SHA. Both are
  public, so the server needs no password for them. They hold only what the repo already shows.
- GitHub secret `DEPLOY_SSH_KEY` is a key that the server only accepts for one thing: running
  `/usr/local/bin/pitch-deploy` (forced command in `/root/.ssh/authorized_keys`; no shell, no forwarding).
- `pitch-deploy` resets the repo to `origin/main` and runs [`deploy.sh`](deploy.sh), which downloads that
  commit's images, starts them with `docker-compose.prod.yml` and waits for the health check. It keeps this
  version and the one before it, and removes older ones.
- Secrets used by the containers live in `/root/cricket-card-game/.env` (gitignored, never in CI).

## When a deploy fails
| The log says | What happened | What to do |
| --- | --- | --- |
| `Back on the previous version` | The new version wasn't healthy. The one before it is live again. | Read the API log above that line, fix it on `dev`, merge again. |
| `The site needs attention` | The new version isn't healthy, and there is no healthy one to go back to. **The site may be down.** | Look at the server: `docker compose -f docker-compose.prod.yml logs --tail 100`. Then start a version that worked, as below. |
| `MB free, need 600` | The disk is nearly full. The site is unchanged. | On the server: `df -h /` and `docker system df`. `docker builder prune -f` clears old build files. Never use `docker volume prune` or `--volumes`: the database is in a volume. |
| `Couldn't download the images` | They aren't published, are still private, or ghcr.io can't be reached. The site is unchanged. | If a newer commit was just pushed, wait for its run. Check that both images are public (below), then re-run the failed jobs. |

Going back changes the images, not the database. **Migrations must only add things** (new tables, new columns
with defaults), so the version before still works with them.

## Manual deploy / rollback
```bash
ssh root@45.74.156.59 /usr/local/bin/pitch-deploy        # deploy current main
```
To roll back, revert the bad commit on `main` and push; the pipeline redeploys.

If that is too slow, start an earlier version on the server by its full commit SHA. It lasts until the next
deploy, or until someone starts the site by hand, so revert on `main` as well:
```bash
cd /root/cricket-card-game && API_IMAGE=ghcr.io/shekhar8352/cricket-card-game-api:<sha> WEB_IMAGE=ghcr.io/shekhar8352/cricket-card-game-web:<sha> docker compose -f docker-compose.prod.yml up -d api web
```

On the server, **always pass `-f docker-compose.prod.yml`**. Without it, Docker reads the development file next
to it, which would replace the live database and Redis containers and open both to the internet.

## Putting back a card lost in a season reset
When a player starts a season, the cards they didn't choose are deleted. A copy of every card they had is kept
in `season_cards` until their next reset. To see a player's lost cards, with the player's name filled in:
```bash
docker compose -f docker-compose.prod.yml exec postgres psql -U cricket cricket -c "SELECT s.card_id, s.player_id, s.rarity, s.level, s.season FROM season_cards s JOIN users u ON u.id = s.user_id WHERE u.username = '<name>' AND s.fate = 'lost'"
```
This puts one back as it was, with its level, path, badge and captain reputation. Running it twice does no harm:
```sql
INSERT INTO cards (id, user_id, player_id, rarity, level, xp, captain_rep, fully_trained, path, path_changed, kept_season, created_at)
SELECT card_id, user_id, player_id, rarity, level, xp, captain_rep, fully_trained, path, path_changed, kept_season, created_at
FROM season_cards WHERE card_id = '<card id>' AND fate = 'lost'
ON CONFLICT (id) DO NOTHING;
```
The card's match ratings are not kept, so its form starts again. The player then has one card more than the
season allows, which does no harm: the limits apply only when choosing.

## GitHub secrets (Settings → Secrets and variables → Actions)
| Name | Value |
| --- | --- |
| `DEPLOY_HOST` | `root@45.74.156.59` |
| `DEPLOY_SSH_KEY` | contents of `~/.ssh/pitch_deploy_key` (private key) |
| `DEPLOY_KNOWN_HOSTS` | contents of `~/.ssh/pitch_known_hosts` |

Publishing the images needs no secret: CI uses the token GitHub gives each run.

## First-time setup of the images
New images start private, even in a public repo, and the server can't download private ones.
1. Actions → CI/CD → **Run workflow**, on `dev`. This publishes both images and deploys nothing.
2. On your GitHub profile, open Packages, then each of the two images → Package settings → Change visibility →
   **Public**. GitHub doesn't let you make them private again.

Nginx site: `/etc/nginx/sites-available/pitch` (from [`nginx-pitch.conf`](nginx-pitch.conf)); TLS via certbot (auto-renew).
