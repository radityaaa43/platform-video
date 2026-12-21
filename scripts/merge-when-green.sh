#!/usr/bin/env bash
# Waits for every check on pull request $1 to finish, then merges it only if all of them passed against the
# current main: a pull request behind main is updated and checked again first, because two pull requests that
# are each green can still break main together (#184 + #186 on 2026-12-21).
# Prints "#<pr> ci=<conclusions> state=<state>". Usage: scripts/merge-when-green.sh <pr> [first-wait-seconds]
set -euo pipefail
pr=${1:?usage: scripts/merge-when-green.sh <pr> [first-wait-seconds]}
sleep "${2:-180}" # checks appear a little after a push

checks() { gh pr view "$pr" --json statusCheckRollup -q "$1" 2>/dev/null || true; }
while :; do
	# An empty rollup means the checks have not registered yet, which must not read as "all finished".
	until [ "$(checks '[.statusCheckRollup[]|select(.status!="COMPLETED")]|length')" = 0 ] &&
		[ -n "$(checks '.statusCheckRollup[0].conclusion')" ]; do
		# A closed pull request never gets checks: stop instead of waiting forever (#239 on 2026-12-21).
		[ "$(gh pr view "$pr" --json state -q .state)" = OPEN ] || { result=NOT_OPEN; break 2; }
		sleep 60
	done
	result=$(checks '[.statusCheckRollup[].conclusion]|unique|join(",")')
	[ "$result" = SUCCESS ] || break
	head=$(gh pr view "$pr" --json headRefOid -q .headRefOid)
	if [ "$(gh api "repos/{owner}/{repo}/compare/main...$head" -q .behind_by)" = 0 ]; then
		gh pr merge "$pr" --merge --delete-branch --match-head-commit "$head" >/dev/null
		break
	fi
	gh pr update-branch "$pr" >/dev/null || { result=CONFLICT; break; }
	sleep 180
done
echo "#$pr ci=$result state=$(gh pr view "$pr" --json state -q .state)"
