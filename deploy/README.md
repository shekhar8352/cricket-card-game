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

### Going back after Season 1 has started
**Don't go back to a version from before the season trophies** (`016_season_trophies.sql`) once a player has chosen
their 14. That version knows nothing of resets. When it starts, it adds the trophies won since the reset on top of
the ones from before it, and raises personal bests to totals nobody reached. They stay wrong after the newer
version is back. It also plays by the old trophy rules. The cards and trophies of a reset stay as they are, and
versions after this one are safe to go back to. Matches that finish on a version from before the season goals
(`017_season_goals.sql`) count towards no goal, and nobody can choose a retired legend until the newer version is back.

Going back to a version from before the match summaries (`018_match_sheets.sql`) is safe. Matches played on it are
added to the Stats page by themselves once the newer version is back.

Going back to a version with match summaries but without the Tactics tab is safe too. Its Stats page starts empty,
because it can't use the newer summaries, and fills up at 2 matches a second. Coming forward again changes nothing on
the other tabs; Tactics fills up at the same pace.

Going back to a version with the Tactics tab but without the numbers for the records (`019_sheet_marks.sql`) changes
nothing on the Stats page. Matches played on it get their numbers once the newer version is back.

If there is no other way, keep a copy of the personal bests **before** starting the old version:
```bash
docker compose -f docker-compose.prod.yml exec postgres psql -U cricket cricket -c "CREATE TABLE kept_bests AS SELECT id, best_trophies, best_at FROM users"
```
When the newer version is live again, put them back. A player whose total is above their old best keeps that total:
```bash
docker compose -f docker-compose.prod.yml exec postgres psql -U cricket cricket -c "UPDATE users u SET best_trophies = greatest(k.best_trophies, u.trophies), best_at = CASE WHEN u.trophies > k.best_trophies THEN u.best_at ELSE k.best_at END FROM kept_bests k WHERE k.id = u.id AND EXISTS (SELECT 1 FROM user_seasons s WHERE s.user_id = u.id)"
```
Then remove the copy with `DROP TABLE kept_bests`.

## Summaries for the Stats page
`match_sheets` holds one small row for each player and ranked match. Rows that are missing or out of date are added
in the background, 2 matches a second (about 8 minutes for 1,000), and the log says `match sheets: added … matches`
at the end. The first release with tactics counts every match again in this way; meanwhile the Overview, Batting and
Bowling tabs go on from the older summaries. A match that can't be counted is logged once each time the API starts, and is left out of the page.

The columns from `019_sheet_marks.sql` hold each match's main numbers for comparing all players. They are filled in
the same way for matches saved before them, and the whole Stats page keeps its figures meanwhile.

Everything in the table comes from the saved matches. To count them all again, empty it and restart the API:
```bash
docker compose -f docker-compose.prod.yml exec postgres psql -U cricket cricket -c "TRUNCATE match_sheets"
docker compose -f docker-compose.prod.yml restart api
```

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

## Putting back trophies lost in a season reset
The same choice cuts a player's trophies. The total they had just before it is kept in `user_seasons`. To see it,
with the player's name filled in:
```bash
docker compose -f docker-compose.prod.yml exec postgres psql -U cricket cricket -c "SELECT s.season, s.trophies_before, s.trophies_start, s.chosen_at FROM user_seasons s JOIN users u ON u.id = s.user_id WHERE u.username = '<name>' ORDER BY s.season"
```
This gives back what one reset took and keeps everything won or lost since. Running it twice does no harm:
```sql
WITH fixed AS (
  UPDATE user_seasons s SET trophies_start = s.trophies_before
  FROM user_seasons old JOIN users u ON u.id = old.user_id
  WHERE u.username = '<name>' AND old.season = <season> AND s.user_id = old.user_id AND s.season = old.season
  RETURNING s.user_id, old.trophies_before - old.trophies_start AS back
)
UPDATE users SET trophies = trophies + back FROM fixed WHERE id = fixed.user_id;
```
Their arena and personal best follow when the API next starts, or after their next ranked match.

## Season goals and retired legends
Goals are counted in `season_goals`, one row each time a player does one. A chosen legend is in `season_legends`.
To see how often a player has done each goal, with the player's name filled in:
```bash
docker compose -f docker-compose.prod.yml exec postgres psql -U cricket cricket -c "SELECT g.season, g.goal, count(*) AS done FROM season_goals g JOIN users u ON u.id = g.user_id WHERE u.username = '<name>' GROUP BY g.season, g.goal ORDER BY g.season, g.goal"
```
How often each goal is needed is in `server/internal/season/goals.go`. To see the legends they chose:
```bash
docker compose -f docker-compose.prod.yml exec postgres psql -U cricket cricket -c "SELECT l.season, l.player_id, l.created_at, c.level, c.id IS NULL AS card_gone FROM season_legends l JOIN users u ON u.id = l.user_id LEFT JOIN cards c ON c.id = l.card_id WHERE u.username = '<name>' ORDER BY l.season"
```
This takes one choice back, so that the player can choose again. **It deletes the legend's card**, and any training
spent on it is lost. `<season>` is the season the legend was earned in. Running it twice does no harm, unless the
player has chosen again in between:
```sql
WITH undone AS (
  DELETE FROM season_legends l USING users u
  WHERE u.username = '<name>' AND l.user_id = u.id AND l.season = <season>
  RETURNING l.card_id
)
DELETE FROM cards WHERE id IN (SELECT card_id FROM undone) RETURNING player_id, level;
```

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
