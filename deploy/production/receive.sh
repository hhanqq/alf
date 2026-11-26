#!/usr/bin/env bash
# Install as a root-owned forced SSH command. See README.md in this directory.
set -euo pipefail
if [[ ! ${SSH_ORIGINAL_COMMAND:-} =~ ^deploy\ ([0-9a-f]{40})\ ([1-9][0-9]{0,15})$ ]]; then
    echo "Expected a deploy command with a commit SHA and run number" >&2
    exit 2
fi
sha=${BASH_REMATCH[1]}
sequence=${BASH_REMATCH[2]}
state=/opt/alf-deploy
config=/opt/alf
mkdir -p "$state/releases"
exec 9>"$state/lock"
flock -w 1200 9
current=$(readlink -f -- "$state/current" || true)
if [[ ! -f "$current/docker-compose.yml" ]]; then current=$config; fi
if [[ -f "$current/.deploy-sequence" ]] && (( sequence < $(<"$current/.deploy-sequence") )); then
    echo "This deploy is older than the active workflow run" >&2
    exit 1
fi
release="$state/releases/$sha"
incoming=$(mktemp -d "$state/incoming.XXXXXXXX")
trap 'rm -rf -- "$incoming"' EXIT
tar -xmf - -C "$incoming" source.tar.gz images.tar.gz
if [[ ! -d "$release" ]]; then
    mkdir "$incoming/source"
    python3 - "$incoming" <<'PY'
from pathlib import Path
import sys, tarfile
incoming = Path(sys.argv[1])
with tarfile.open(incoming / 'source.tar.gz') as archive:
    archive.extractall(incoming / 'source', filter='data')
PY
    # Bind mounts must also be readable by the non-root importer and profiler.
    chmod -R a+rX "$incoming/source/data"
    mv "$incoming/source" "$release"
fi
docker load -i "$incoming/images.tar.gz"
for name in alf-go alf-ml; do
    actual=$(docker image inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$name:$sha")
    [[ "$actual" == "$sha" ]] || { echo "Wrong revision on $name" >&2; exit 1; }
done

compose() {
    local dir=$1; shift
    local revision=${dir##*/}
    if [[ "$dir" == "$config" ]]; then revision=latest; fi
    ALF_GO_IMAGE="alf-go:$revision" ALF_ML_IMAGE="alf-ml:$revision" \
        docker compose -p alf --project-directory "$dir" --env-file "$config/.env" \
        -f "$dir/docker-compose.yml" -f "$config/docker-compose.override.yml" "$@"
}

verify() {
    local dir=$1 service id
    for service in api collector pipeline ml; do
        id=$(compose "$dir" ps -q "$service") || return 1
        [[ -n "$id" ]] || return 1
        [[ $(docker inspect -f '{{index .Config.Labels "org.opencontainers.image.revision"}}' "$id") == "$sha" ]] || return 1
    done
    curl --fail --silent --show-error --max-time 5 --retry 8 --retry-all-errors http://127.0.0.1:8080/api/health
}

if ! compose "$release" up -d --no-build --pull missing || ! verify "$release"; then
    echo "Deployment failed. Restoring the previous application version." >&2
    compose "$current" up -d --no-build --pull never
    exit 1
fi
printf '%s\n' "$sequence" > "$release/.deploy-sequence"
if [[ "$current" != "$release" ]]; then
    ln -sfnT "$current" "$state/previous"
fi
ln -s "$release" "$incoming/current"
mv -Tf "$incoming/current" "$state/current"
echo "Active release: $sha"

# Keep the active and previous releases. Only remove images tagged by this deployment.
previous=$(readlink -f "$state/previous" || true)
for dir in "$state"/releases/*; do
    old=${dir##*/}
    if [[ $old =~ ^[0-9a-f]{40}$ && "$dir" != "$release" && "$dir" != "$previous" ]]; then
        docker image rm "alf-go:$old" "alf-ml:$old" >/dev/null 2>&1 || true
        rm -rf -- "$dir"
    fi
done
