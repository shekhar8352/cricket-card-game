#!/usr/bin/env bash
# Tests deploy.sh without a server: docker, git, curl, df, flock and sleep are
# stand-ins that record what they were asked to do. Run: bash deploy/test-deploy.sh
set -uo pipefail

here="$(cd "$(dirname "${BASH_SOURCE[0]}")" && pwd)"
work="$(mktemp -d)"
trap 'rm -rf "$work"' EXIT

REG=ghcr.io/shekhar8352/cricket-card-game
NEW=1111111111111111111111111111111111111111
OLD=2222222222222222222222222222222222222222
OLDER=3333333333333333333333333333333333333333
fails=0

mkdir -p "$work/bin"
stub() { cat > "$work/bin/$1"; chmod +x "$work/bin/$1"; }

stub docker <<'EOF'
#!/usr/bin/env bash
# Only the calls deploy.sh should make; anything else fails the case.
echo "api=${API_IMAGE:-} web=${WEB_IMAGE:-} | docker $*" >> "$FAKE/calls"
reg=ghcr.io/shekhar8352/cricket-card-game
prod="compose -f docker-compose.prod.yml"
case "$*" in
  "$prod ps -q api") if [ -s "$FAKE/running-api" ]; then echo cid-api; fi ;;
  "$prod ps -q web") if [ -s "$FAKE/running-web" ]; then echo cid-web; fi ;;
  "inspect --format {{.Config.Image}} cid-api") [ -z "${INSPECT_FAILS:-}" ] && cat "$FAKE/running-api" ;;
  "inspect --format {{.Config.Image}} cid-web") cat "$FAKE/running-web" ;;
  "$prod pull --quiet api web") [ -z "${SLOWLY:-}" ] || /bin/sleep 0.2; [ -z "${PULL_FAILS:-}" ] ;;
  "$prod up -d --no-build --remove-orphans")
    [ -n "${UP_FAILS_FOR:-}" ] && [[ "${API_IMAGE:-}" == *"$UP_FAILS_FOR"* ]] && exit 1
    echo "${API_IMAGE:-}" > "$FAKE/running-api"; echo "${WEB_IMAGE:-}" > "$FAKE/running-web" ;;
  "$prod ps") ;;
  "$prod logs --tail 50 api") echo "api log line" ;;
  "image ls --format {{.Repository}}:{{.Tag}} $reg-api" | "image ls --format {{.Repository}}:{{.Tag}} $reg-web")
    grep "^${*: -1}:" "$FAKE/tags" || true ;;
  "tag "* | "rmi $reg-api:"* | "rmi $reg-web:"* | "image prune -f") ;;
  *) echo "docker $*" >> "$FAKE/unexpected"; exit 1 ;;
esac
EOF
stub git <<'EOF'
#!/usr/bin/env bash
echo "git $*" >> "$FAKE/calls"
case "$*" in
  "rev-parse HEAD") echo "$SHA" ;;
  "rev-parse --short HEAD") echo "${SHA:0:7}" ;;
  log*) echo "${SHA:0:7} a commit" ;;
esac
EOF
# The API answers unless its running image matches UNHEALTHY_FOR; the web page unless
# its image matches WEB_DOWN_FOR. No other address answers.
stub curl <<'EOF'
#!/usr/bin/env bash
echo "curl ${*: -1}" >> "$FAKE/calls"
case "${*: -1}" in
  http://127.0.0.1:8000/health) [ -z "${UNHEALTHY_FOR:-}" ] || ! grep -qE "$UNHEALTHY_FOR" "$FAKE/running-api" ;;
  http://127.0.0.1:8080/) [ -z "${WEB_DOWN_FOR:-}" ] || ! grep -qE "$WEB_DOWN_FOR" "$FAKE/running-web" ;;
  *) exit 7 ;;
esac
EOF
stub df <<'EOF'
#!/usr/bin/env bash
echo "Filesystem 1048576-blocks Used Available Capacity Mounted on"
echo "/dev/disk 6900 100 ${FREE_MB:-1400} 80% /"
EOF
stub flock <<<$'#!/bin/sh\necho "flock $*" >> "$FAKE/calls"'
stub sleep <<<$'#!/bin/sh\n[ -z "$SLOWLY" ] || /bin/sleep 0.02'

# deploy NAME [VAR=value ...]: runs deploy.sh in a fresh folder. "running" is
# what the two services run beforehand ("" for nothing).
deploy() {
  name=$1; shift
  FAKE="$work/run"; rm -rf "$FAKE"; mkdir -p "$FAKE/deploy"
  cp "$here/deploy.sh" "$FAKE/deploy/"
  : > "$FAKE/calls"; printf '%s' "${running_api-$REG-api:$OLD}" > "$FAKE/running-api"
  printf '%s' "${running_web-$REG-web:$OLD}" > "$FAKE/running-web"
  for s in api web; do
    for t in "$NEW" "$OLD" "$OLDER" 4444444 5555555 main '<none>'; do echo "$REG-$s:$t"; done
  done > "$FAKE/tags"
  echo "postgres:16-alpine" >> "$FAKE/tags"
  if [ -n "${listener_leaves:-}" ]; then
    # CI's connection drops: whoever reads the output stops after a few lines.
    { env FAKE="$FAKE" SHA="$NEW" SLOWLY=1 PATH="$work/bin:$PATH" "$@" bash "$FAKE/deploy/deploy.sh" 2>&1; echo $? > "$FAKE/code"; } | head -n 2 > "$FAKE/out"
    code="$(cat "$FAKE/code")"
  else
    env FAKE="$FAKE" SHA="$NEW" SLOWLY='' PATH="$work/bin:$PATH" "$@" bash "$FAKE/deploy/deploy.sh" > "$FAKE/out" 2>&1
    code=$?
  fi
  ok "makes only the docker calls it should: $(cat "$FAKE/unexpected" 2>/dev/null)" [ ! -e "$FAKE/unexpected" ]
}
ok() { # ok WHAT CONDITION...
  local what=$1; shift
  if "$@"; then return; fi
  fails=$((fails + 1)); echo "FAIL $name: $what"; sed 's/^/     out: /' "$FAKE/out" | tail -5; sed 's/^/     call: /' "$FAKE/calls" | tail -12
}
exits() { [ "$code" -eq "$1" ]; }
says() { grep -qF -- "$1" "$FAKE/out"; }
called() { grep -qE -- "$1" "$FAKE/calls"; }
not() { ! "$@"; }
ups() { [ "$(grep -c ' up ' "$FAKE/calls")" -eq "$1" ]; }
up_was() { [ "$(grep ' up ' "$FAKE/calls" | sed -n "${1}p")" = "api=$2 web=$3 | docker compose -f docker-compose.prod.yml up -d --no-build --remove-orphans" ]; }
removed() { grep -oE 'docker rmi .*' "$FAKE/calls" | sort | cut -d' ' -f3; }
git_calls() { grep '^git' "$FAKE/calls"; }
before() { [ "$(grep -nE "$1" "$FAKE/calls" | head -1 | cut -d: -f1)" -lt "$(grep -nE "$2" "$FAKE/calls" | head -1 | cut -d: -f1)" ]; }

deploy "healthy release"
ok "exits 0" exits 0
ok "starts the new images once" ups 1
ok "with both images at the new commit" up_was 1 "$REG-api:$NEW" "$REG-web:$NEW"
ok "downloads the new images" called "^api=$REG-api:$NEW web=$REG-web:$NEW .* pull .*api web$"
ok "downloads before it starts them" before ' pull ' ' up '
ok "takes the lock first" before '^flock -w 600 9$' '^git'
ok "syncs to main and keeps ignored files such as .env" [ "$(git_calls)" = "git fetch --prune origin main
git reset --hard origin/main
git clean -fd
git log --oneline -1
git rev-parse HEAD
git rev-parse --short HEAD" ]
ok "checks the API" called '^curl http://127.0.0.1:8000/health$'
ok "checks the web page" called '^curl http://127.0.0.1:8080/$'
ok "points main at the new API" called "docker tag $REG-api:$NEW $REG-api:main$"
ok "points main at the new web" called "docker tag $REG-web:$NEW $REG-web:main$"
ok "removes only versions older than the previous one" [ "$(removed)" = "$(for s in api web; do for t in "$OLDER" 4444444 5555555; do echo "$REG-$s:$t"; done; done | sort)" ]
ok "clears untagged images" called 'docker image prune -f$'

deploy "disk nearly full" FREE_MB=599
ok "fails" exits 1
ok "says how much is free" says "599 MB free, need 600"
ok "downloads nothing" not called ' pull '
ok "starts nothing" ups 0

deploy "just enough disk" FREE_MB=600
ok "exits 0" exits 0
ok "starts the new images" ups 1

deploy "images not published" PULL_FAILS=1
ok "fails" exits 1
ok "names the commit" says "Couldn't download the images for $NEW"
ok "starts nothing" ups 0
ok "removes nothing" not called 'docker rmi'

# The first release this way: the server still runs images it built itself.
running_api=cricket-card-game-api running_web=cricket-card-game-web
deploy "unhealthy, old local names were running" UNHEALTHY_FOR="$NEW"
ok "fails" exits 1
ok "shows the API log" says "api log line"
ok "starts twice" ups 2
ok "goes back to exactly what was running" up_was 2 cricket-card-game-api cricket-card-game-web
ok "says so" says "Back on the previous version"
ok "keeps a by-hand start on the live API" called "docker tag cricket-card-game-api $REG-api:main$"
ok "keeps a by-hand start on the live web" called "docker tag cricket-card-game-web $REG-web:main$"
ok "doesn't point main at the bad version" not called "docker tag .*$NEW"
ok "removes nothing" not called 'docker rmi'
unset running_api running_web

deploy "new containers don't start" UP_FAILS_FOR="$NEW"
ok "fails" exits 1
ok "goes back" up_was 2 "$REG-api:$OLD" "$REG-web:$OLD"
ok "says so" says "Back on the previous version"

deploy "web page doesn't answer" WEB_DOWN_FOR="$NEW"
ok "fails" exits 1
ok "goes back" up_was 2 "$REG-api:$OLD" "$REG-web:$OLD"

listener_leaves=1
deploy "CI's connection drops, unhealthy" UNHEALTHY_FOR="$NEW"
ok "still goes back" up_was 2 "$REG-api:$OLD" "$REG-web:$OLD"
ok "still fails" exits 1
deploy "CI's connection drops, healthy"
ok "still finishes" called "docker tag $REG-web:$NEW $REG-web:main$"
unset listener_leaves

deploy "can't tell what is running" INSPECT_FAILS=1
ok "fails" not exits 0
ok "starts nothing" ups 0

deploy "previous version is unhealthy too" UNHEALTHY_FOR="$NEW|$OLD"
ok "fails" exits 1
ok "doesn't claim it went back" not says "Back on the previous version"
ok "says the site needs attention" says "The previous version isn't healthy either"

running_api="$REG-api:$NEW" running_web="$REG-web:$NEW"
deploy "same commit again, unhealthy" UNHEALTHY_FOR="$NEW"
ok "fails" exits 1
ok "doesn't go back to itself" ups 1
ok "says the site needs attention" says "There is no other version to go back to. The site needs attention."
unset running_api running_web

running_api='' running_web=''
deploy "nothing was running, unhealthy" UNHEALTHY_FOR="$NEW"
ok "fails" exits 1
ok "has nothing to go back to" ups 1
ok "says the site needs attention" says "There is no other version to go back to. The site needs attention."
deploy "nothing was running, healthy"
ok "exits 0" exits 0
unset running_api running_web

if [ "$fails" -eq 0 ]; then echo "deploy.sh: all cases pass"; else echo "deploy.sh: $fails checks failed"; exit 1; fi
