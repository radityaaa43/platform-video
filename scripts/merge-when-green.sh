#!/usr/bin/env bash
# Waits for every check on pull request $1 to finish, then merges it only if all of them passed.
# Prints "#<pr> ci=<conclusions> state=<state>". Usage: scripts/merge-when-green.sh <pr> [first-wait-seconds]
set -euo pipefail
pr=${1:?usage: scripts/merge-when-green.sh <pr> [first-wait-seconds]}
sleep "${2:-180}" # checks appear a little after a push

checks() { gh pr view "$pr" --json statusCheckRollup -q "$1" 2>/dev/null || true; }
# An empty rollup means the checks have not registered yet, which must not read as "all finished".
until [ "$(checks '[.statusCheckRollup[]|select(.status!="COMPLETED")]|length')" = 0 ] &&
	[ -n "$(checks '.statusCheckRollup[0].conclusion')" ]; do
	sleep 60
done
result=$(checks '[.statusCheckRollup[].conclusion]|unique|join(",")')
if [ "$result" = SUCCESS ]; then
	gh pr merge "$pr" --merge --delete-branch >/dev/null
fi
echo "#$pr ci=$result state=$(gh pr view "$pr" --json state -q .state)"
