#!/usr/bin/env bash
# chain-container.sh — the governed container invocation of scripts/chain.sh.
#
# Cache doctrine (go-lane TIC, measured): GOMODCACHE/GOCACHE live in the
# shared linux-native volumes — concurrency-safe in Go (two parallel builds
# measured rc=0×2; unlike rust per-instance targets, no per-instance volume
# is needed). Zero artifacts in the checkout: the NTFS wall (write 90x,
# read-back 447x — RS-W62) never gets paid because Go writes nothing here.
#
# Oracle lifecycle (GO-W01b): the PG parity harness is fail-closed, so the
# chain NEEDS a live PostgreSQL 18 oracle. This wrapper auto-provisions an
# ephemeral postgres:18.4 container per run — --rm, unique name, killed in
# the EXIT trap whatever happens. Zero persistent state, zero manual
# management, zero orphans by construction. Concurrent chain runs get
# independent oracles (unique names).
#
# Host-side glue, Windows machine doctrine: resolves its own repo location,
# works identically for the machine checkout and any lane clone.
# Byte-equivalent across the go lane library repos — self-locating, never
# edited per repo.
set -euo pipefail

REPO_ROOT="$(cd "$(dirname "$0")/.." && pwd)"
REPO_NAME="$(basename "$REPO_ROOT")"

# git-bash: pwd -W emits the Windows form (D:/git/primebrick/...) — the form
# docker.exe understands as a mount source. Linux hosts: plain pwd.
if WIN_ROOT="$(cd "$REPO_ROOT" && pwd -W 2>/dev/null)"; then :; else WIN_ROOT="$REPO_ROOT"; fi
WIN_ROOT="${WIN_ROOT%/.}"

case "$WIN_ROOT" in
  D:/git/primebrick/*)
    REL="${WIN_ROOT#D:/git/primebrick/}"
    ;;
  *)
    echo "chain-container: repo fuori da D:/git/primebrick ($WIN_ROOT) — la macchina canonica monta quel solo albero; rifiuto invece di indovinare il mount" >&2
    exit 2
    ;;
esac

IMAGE="${REPO_NAME}:dev"
NETWORK="primebrick-decimal-test"
ORACLE="spec-go-decimal-oracle-$$-${RANDOM}"

cleanup() {
  MSYS_NO_PATHCONV=1 docker stop "$ORACLE" >/dev/null 2>&1 || true
}
trap cleanup EXIT

MSYS_NO_PATHCONV=1 docker network inspect "$NETWORK" >/dev/null 2>&1   || MSYS_NO_PATHCONV=1 docker network create "$NETWORK" >/dev/null

echo "chain-container: provisioning ephemeral oracle $ORACLE"
MSYS_NO_PATHCONV=1 docker run -d --rm --name "$ORACLE" --label com.docker.compose.project=prime-bricks-specs --network "$NETWORK"   -e POSTGRES_PASSWORD=postgres postgres:18.4 >/dev/null

READY=0
for _ in $(seq 1 30); do
  if MSYS_NO_PATHCONV=1 docker exec "$ORACLE" pg_isready -U postgres >/dev/null 2>&1; then READY=1; break; fi
  sleep 1
done
if [ "$READY" != "1" ]; then
  echo "chain-container: oracle never became ready — chain RED by design (fail-closed)" >&2
  exit 1
fi

MSYS_NO_PATHCONV=1 docker run --rm   --name "spec-go-chain-${REPO_NAME}-$$" --label com.docker.compose.project=prime-bricks-specs --network "$NETWORK"   -e "PBDG_PG_DSN=host=$ORACLE user=postgres password=postgres dbname=postgres"   -v "D:/git/primebrick:/ws"   -v primebrick-go-modcache:/go-modcache   -v primebrick-go-buildcache:/go-buildcache   -e GOMODCACHE=/go-modcache   -e GOCACHE=/go-buildcache   -w "/ws/${REL}"   "$IMAGE" bash scripts/chain.sh "$@"
