#!/bin/bash
# Seeds a development Gerrit with test data: applies the REST requests in SEED_FILE
# (testing/seed/gerrit.seed) as admin, and registers SEED_SSH_KEY as admin's SSH key.
# Runs in the gerrit-seed compose service (testing/gerrit-seed.yml), or by hand against a
# Gerrit on this machine. It refuses any other server, so it can't write to a real one.
#
# Usage: GERRIT_URL=http://127.0.0.1:18080 SEED_SSH_KEY=key.pub scripts/gerrit_seed.sh
#   GERRIT_URL    default http://127.0.0.1:18080
#   SEED_FILE     default testing/seed/gerrit.seed, next to this script
#   SEED_SSH_KEY  optional public key file for admin
set -eufo pipefail

readonly url="${GERRIT_URL:-http://127.0.0.1:18080}"
readonly seed_file="${SEED_FILE:-$(dirname -- "$0")/../testing/seed/gerrit.seed}"
readonly ssh_key="${SEED_SSH_KEY:-}"
# The image's built-in development account.
readonly auth='admin:secret'

case "$url" in
http://gerrit:* | http://127.0.0.1:* | http://localhost:*) ;;
*)
	echo "gerrit_seed: refusing to seed $url: only a local development Gerrit" >&2
	exit 1
	;;
esac

# request METHOD PATH [BODY]: prints the HTTP status of an API call as admin.
request() {
	local method="$1"
	local path="$2"
	local body="${3:-}"
	local args=(
		--silent
		--output /dev/null
		--write-out '%{http_code}'
		--user "$auth"
		--request "$method"
	)
	if [ -n "$body" ]; then
		args+=(
			--header 'Content-Type: application/json'
			--data-raw "$body"
		)
	fi
	curl "${args[@]}" "$url/a/$path"
}

# add_ssh_key: registers ssh_key as admin's SSH key, when there is one.
add_ssh_key() {
	local status
	if [ -z "$ssh_key" ]; then
		return
	fi
	status="$(
		curl \
			--silent \
			--output /dev/null \
			--write-out '%{http_code}' \
			--user "$auth" \
			--header 'Content-Type: text/plain' \
			--data-binary "@$ssh_key" \
			"$url/a/accounts/self/sshkeys"
	)"
	if [ "$status" = 201 ]; then
		return
	fi
	echo "gerrit_seed: adding admin's SSH key returned HTTP $status" >&2
	exit 1
}

# stop_if_exists PATH: ends the script quietly when PATH already exists in Gerrit.
stop_if_exists() {
	local path="$1"
	if [ "$(request GET "$path")" != 200 ]; then
		return
	fi
	echo "Already seeded ($path exists)"
	exit 0
}

# apply METHOD PATH [BODY]: makes one seed request; 409 (already exists) counts as done.
apply() {
	local method="$1"
	local path="$2"
	local body="${3:-}"
	local status
	status="$(request "$method" "$path" "$body")"
	case "$status" in
	200 | 201 | 204 | 409) return ;;
	esac
	echo "gerrit_seed: $method $path returned HTTP $status" >&2
	exit 1
}

add_ssh_key
count=0
while read -r method path body; do
	if [[ -z "$method" || "$method" == '#'* ]]; then
		continue
	fi
	if [ "$method" = SKIP_IF_EXISTS ]; then
		stop_if_exists "$path"
		continue
	fi
	apply "$method" "$path" "$body"
	count=$((count + 1))
done <"$seed_file"
echo "Seeded $count requests from $(basename -- "$seed_file")"
