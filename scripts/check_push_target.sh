#!/bin/bash
# Git pre-push check (run by .githooks/pre-push): refuses any push that updates or deletes main
# on the remote, so changes reach main only through a pull request with green CI. Branches and
# tags push normally. Emergency bypass: git push --no-verify (only when the maintainer asks).
#
# Git passes one line per ref on stdin: <local ref> <local sha> <remote ref> <remote sha>
set -eufo pipefail

status=0
while read -r _local_ref _local_sha remote_ref _remote_sha; do
	if [ "$remote_ref" = refs/heads/main ]; then
		echo 'Refusing to push to main: open a pull request instead.' >&2
		echo '(Emergency bypass: git push --no-verify)' >&2
		status=1
	fi
done

exit "$status"
