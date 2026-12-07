#!/bin/bash
# Waits until the gerrit compose service answers HTTP requests, or fails after 3 minutes
# with its last log lines. Expects COMPOSE_FILE and COMPOSE_PROJECT_NAME to be set.
# Usage: docker/wait_for_up.sh
set -eufo pipefail

is_up() {
	docker compose exec -T gerrit \
		curl --silent --fail http://localhost:8080/config/server/version \
		>/dev/null 2>&1
}

# give_up_after SECONDS: fails with the last log lines once the wait has taken that long.
give_up_after() {
	local limit="$1"
	if ((SECONDS < limit)); then
		return
	fi
	echo " - Not ready after ${SECONDS}s" >&2
	docker compose logs --tail 50 gerrit >&2
	exit 1
}

# Prints a dot every 2 seconds so it's clear it hasn't hung.
printf 'Waiting for Gerrit (%s) to be up' "$COMPOSE_PROJECT_NAME"
until is_up; do
	give_up_after 180
	printf '.'
	sleep 2
done
echo " - Done after ${SECONDS}s"
