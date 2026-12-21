#!/usr/bin/env bash
# Deploys origin/main on the server. CI builds and publishes the images first; this
# downloads and starts them, and goes back to the running ones if they aren't healthy.
# CI runs it over SSH with a deploy key that is locked to this script (see
# deploy/README.md). Safe to run by hand too. Tests: bash deploy/test-deploy.sh
#
# The work is inside functions, and main and exit share the last line, so bash has
# read the whole file before git rewrites it. The last line also keeps the deploy going
# if CI's connection drops: writing to it would otherwise stop the script halfway, with
# an unhealthy version live.
set -euo pipefail

IMAGES=ghcr.io/shekhar8352/cricket-card-game # followed by -api or -web
MIN_FREE_MB=600

compose() { docker compose -f docker-compose.prod.yml "$@"; }

# The image a service is running; empty if it isn't running.
running() {
  local id
  id="$(compose ps -q "$1")"
  [ -z "$id" ] || docker inspect --format '{{.Config.Image}}' "$id"
}

# Starts the images in API_IMAGE and WEB_IMAGE and gives the site about two minutes to answer.
start() {
  compose up -d --no-build --remove-orphans || return 1
  for _ in $(seq 1 60); do
    if curl -fsS -m 5 http://127.0.0.1:8000/health >/dev/null && curl -fsS -m 5 -o /dev/null http://127.0.0.1:8080/; then
      return 0
    fi
    sleep 2
  done
  return 1
}

main() {
  local repo branch sha old_api old_web new_api new_web free_mb s image
  repo="$(cd "$(dirname "$(readlink -f "${BASH_SOURCE[0]}")")/.." && pwd)"
  branch="${DEPLOY_BRANCH:-main}"
  cd "$repo"

  # One deploy at a time.
  exec 9>/tmp/pitch-deploy.lock
  flock -w 600 9

  echo "==> syncing $repo to origin/$branch"
  git fetch --prune origin "$branch"
  git reset --hard "origin/$branch"
  git clean -fd   # untracked files go; ignored ones (.env) stay
  echo "    at $(git log --oneline -1)"

  sha="$(git rev-parse HEAD)"
  new_api="$IMAGES-api:$sha" new_web="$IMAGES-web:$sha"
  old_api="$(running api)"
  old_web="$(running web)"

  # A full disk would take the database down with it.
  free_mb="$(df -Pm . | awk 'NR == 2 { print $4 }')"
  if [ "$free_mb" -lt "$MIN_FREE_MB" ]; then
    echo "!! $free_mb MB free, need $MIN_FREE_MB. The site is unchanged. To see what is using the disk: docker system df"
    exit 1
  fi

  export API_IMAGE="$new_api" WEB_IMAGE="$new_web"
  echo "==> downloading the images"
  if ! compose pull --quiet api web; then
    echo "!! Couldn't download the images for $sha. The site is unchanged."
    echo "   If a newer commit was just pushed, its own run will publish and deploy it."
    exit 1
  fi

  echo "==> starting the new version"
  if ! start; then
    echo "!! The new version isn't healthy"
    compose ps || true
    compose logs --tail 50 api || true
    if [ -n "$old_api" ] && [ -n "$old_web" ] && [ "$old_api $old_web" != "$new_api $new_web" ]; then
      echo "==> going back to $old_api and $old_web"
      export API_IMAGE="$old_api" WEB_IMAGE="$old_web"
      if start; then
        docker tag "$old_api" "$IMAGES-api:main" || true
        docker tag "$old_web" "$IMAGES-web:main" || true
        echo "==> Back on the previous version. The new one is not live."
      else
        echo "!! The previous version isn't healthy either. The site needs attention."
      fi
    else
      echo "!! There is no other version to go back to. The site needs attention."
    fi
    exit 1
  fi

  # Starting the site by hand (docker compose -f docker-compose.prod.yml up -d) uses
  # main, so keep it on the live version.
  docker tag "$new_api" "$IMAGES-api:main"
  docker tag "$new_web" "$IMAGES-web:main"

  # Keep this version and the one before it.
  for s in api web; do
    docker image ls --format '{{.Repository}}:{{.Tag}}' "$IMAGES-$s" | while read -r image; do
      case "$image" in
        "$new_api" | "$new_web" | "$old_api" | "$old_web" | *:main | *'<none>'*) ;;
        *) docker rmi "$image" >/dev/null || true ;;
      esac
    done
  done
  docker image prune -f >/dev/null
  echo "==> deployed $(git rev-parse --short HEAD), $(df -Pm . | awk 'NR == 2 { print $4 }') MB free"
}

main "$@" 2>&1 | { trap '' PIPE; while IFS= read -r line; do printf '%s\n' "$line" 2>/dev/null || true; done; }; exit
