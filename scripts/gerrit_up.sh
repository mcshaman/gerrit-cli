#!/bin/bash
# Starts a Gerrit in Docker for development (docker/docker-compose.yml), or keeps it running,
# and seeds it with the test data in testing/seed/gerrit.seed. It listens on 127.0.0.1 only,
# so write commands are safe to try against it. It copies the gerrit and ssh config in
# testing/gerrit/ to .gerrit-dev/<compose project>/ (gitignored), next to a new SSH key for
# admin. Settings: scripts/lib/gerrit_dev.sh.
# Usage: scripts/gerrit_up.sh
set -eufo pipefail

PROJECT_DIR="$(cd -- "$(dirname -- "$0")/.." && pwd)"
cd "$PROJECT_DIR"
# shellcheck source=scripts/lib/gerrit_dev.sh
source scripts/lib/gerrit_dev.sh

# render TEMPLATE DEST: copies TEMPLATE to DEST with its ${...} values filled in.
render() {
	local template="$1"
	local dest="$2"
	sed \
		-e "s|\${COMPOSE_PROJECT_NAME}|$COMPOSE_PROJECT_NAME|g" \
		-e "s|\${GERRIT_SSH_PORT}|$GERRIT_SSH_PORT|g" \
		-e "s|\${GERRIT_HTTP_PORT}|$GERRIT_HTTP_PORT|g" \
		-e "s|\${STATE_DIR}|$state_dir|g" \
		"$template" >"$dest"
}

mkdir -p "$state_dir"
if [ ! -f "$state_dir/id_ed25519" ]; then
	ssh-keygen \
		-q \
		-t ed25519 \
		-N '' \
		-C 'gerrit-cli dev' \
		-f "$state_dir/id_ed25519"
fi
render testing/gerrit/ssh_config "$state_dir/ssh_config"
render testing/gerrit/config.yaml "$config_file"
# It holds admin's HTTP password, and gerrit refuses a config file with a token others can read.
chmod 600 "$config_file"

docker compose up -d gerrit
docker/wait_for_up.sh
docker compose run --rm gerrit-seed
echo "Gerrit is at http://127.0.0.1:$GERRIT_HTTP_PORT (admin / secret), ssh port $GERRIT_SSH_PORT."
echo "Point gerrit at it with: export GERRIT_CONFIG=$config_file"
# These override the config file, so gerrit would not use this Gerrit.
for name in GERRIT_HOST GERRIT_PORT GERRIT_USER GERRIT_SSH_COMMAND; do
	if [ -z "${!name+set}" ]; then
		continue
	fi
	echo "Warning: $name is set and overrides that config file; unset it first." >&2
done
