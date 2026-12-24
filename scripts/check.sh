#!/usr/bin/env bash
# The one quality gate, run by CI and by developers. `scripts/check.sh fast` skips Docker and
# PostgreSQL; the pre-commit hook uses it. CI runs `web`, `go` in shards (GO_SHARD=k/n runs every n-th internal/api test
# from the k-th) and `e2e` in jobs of a few Playwright groups (E2E_GROUPS=a+b, see web/e2e/README.md), all in
# parallel; no argument runs everything. A shard or group job skips the checks CI's web job has already run once.
set -euo pipefail
cd "$(dirname "$0")/.."
command -v go >/dev/null || PATH="/c/Program Files/Go/bin:$PATH" # Windows shells opened before the Go install
export MSYS_NO_PATHCONV=1                                          # Git Bash: keep docker -v/-w paths as written

step() { printf '\n== %s\n' "$1"; }

mode=${1:-all}
case $mode in all | fast | go | web | e2e) ;; *) echo "usage: scripts/check.sh [fast|go|web|e2e]"; exit 2 ;; esac
part=${GO_SHARD:-}${E2E_GROUPS:-} # set in CI's go and e2e jobs

if [ -z "$part" ]; then
	step gofmt
	unformatted=$(git ls-files -z '*.go' | xargs -0 gofmt -l) # tracked files only: agent worktrees under .claude/ are not ours
	[ -z "$unformatted" ] || { echo "$unformatted"; exit 1; }

	step "docs are English"
	# Indonesian function words appear only in Indonesian prose; quoted UI copy (nouns, labels) passes,
	# and so do the rows of the UI label table in GLOSSARY.md.
	prose=$(git ls-files -z '*.md' | xargs -0 grep -nwiE 'yang|dan|untuk|dengan|tidak|adalah' | grep -v '^GLOSSARY\.md:[0-9]*:|' || true)
	if [ -n "$prose" ]; then
		echo "$prose"
		echo "Docs must be English (AGENTS.md). Translate the lines above."
		exit 1
	fi

	step "vendored skills match skills-lock.json"
	# Each "<copy>": "<tree>" pair under "copies"; checks the staged tree, so a hand edit fails pre-commit.
	locked=$(grep -oE '"\.(claude|agents)/skills/[^"]+": "[0-9a-f]{40}"' skills-lock.json | tr -d '":') ||
		{ echo 'skills-lock.json lists no copies (expected "<copy>": "<tree>" lines).'; exit 1; }
	echo "$locked" | while read -r copy tree; do
		actual=$(git write-tree --prefix="$copy/")
		[ "$actual" = "$tree" ] || { echo "$copy is $actual, lock says $tree. Re-vendor and update the lock."; exit 1; }
	done
	for copy in $(git ls-files .claude/skills .agents/skills | cut -d/ -f1-3 | sort -u); do
		echo "$locked" | grep -q "^$copy " || { echo "$copy is not in skills-lock.json. Review it, then lock it."; exit 1; }
	done

	step "go vet"
	go vet ./...
fi
[ "$mode" = fast ] && exit 0

goJob() { [ "$mode" = go ] || [ "$mode" = all ]; }   # the steps the go job runs
webJob() { [ "$mode" = web ] || [ "$mode" = all ]; } # the steps the web job runs
e2eJob() { [ "$mode" = e2e ] || [ "$mode" = all ]; } # the steps each e2e job runs
shard=${GO_SHARD:-1/1} k=${shard%/*} n=${shard#*/} # shard 1 also runs the packages other than internal/api

# CI runs these once, in the web job; on a developer's machine `web` alone needs no Docker.
if [ -z "$part" ] && { goJob || [ -n "${CI:-}" ]; }; then
	step "sqlc generated code is current"
	docker run --rm -v "$PWD:/src" -w /src \
		sqlc/sqlc:1.31.1@sha256:70f53171d27b2424e9358869975455a6e955a5aa8e58a998a270a6e34e525537 diff

	step "gitleaks (committed history)"
	# In a worktree .git is a file pointing outside the mount, so mount the shared git dir and point GIT_DIR into it.
	common=$(git rev-parse --path-format=absolute --git-common-dir)
	gitdir=$(git rev-parse --path-format=absolute --git-dir)
	docker run --rm -v "$PWD:/repo" -v "$common:/gitc" -e GIT_DIR="/gitc${gitdir#"$common"}" -e GIT_WORK_TREE=/repo \
		-e GIT_CONFIG_COUNT=1 -e GIT_CONFIG_KEY_0=safe.directory -e GIT_CONFIG_VALUE_0='*' \
		zricethezav/gitleaks:v8.30.1@sha256:c00b6bd0aeb3071cbcb79009cb16a60dd9e0a7c60e2be9ab65d25e6bc8abbb7f \
		git /repo --no-banner --redact
fi

# The tests need FFmpeg; CI installs it while npm and the compiler work, and the steps that need it wait for it.
ffmpeg=
if [ -n "${CI:-}" ] && [ "$mode" != web ]; then scripts/ci-ffmpeg.sh & ffmpeg=$!; fi

if webJob || e2eJob; then
	step "web dependencies"
	build=
	if e2eJob; then go build ./cmd/... ./internal/testdb/e2edb & build=$!; fi # Playwright starts them with go run
	(cd web && npm ci --no-audit --no-fund)
fi
if webJob; then
	step "generated API client matches api/openapi.yaml"
	(cd web && npm run --silent gen:api)
	git diff --exit-code -- web/src/api/schema.d.ts ||
		{ echo "web/src/api/schema.d.ts drifted from api/openapi.yaml: commit the regenerated file."; exit 1; }

	step "web: TypeScript strict, ESLint, Vitest"
	(cd web && npm run --silent typecheck && npm run --silent lint && npm run --silent test)
fi
if webJob || e2eJob; then
	step "web: Vite build"
	(cd web && npm run --silent build)
	[ -z "$build" ] || wait "$build"
fi

export TEST_DATABASE_URL="${TEST_DATABASE_URL:-postgres://platform:platform@127.0.0.1:5432/platform_test?sslmode=disable}"
if goJob; then
	step "go test (shard $shard)"
	# Local default: internal/api takes over the 10 min go test default when several agents share one PostgreSQL; CI sets its own flags.
	flags=${GOTESTFLAGS:--timeout 45m}
	if [ "$n" = 1 ]; then
		[ -z "$ffmpeg" ] || wait "$ffmpeg"
		go test $flags ./...
	else
		api=github.com/radityaaa43/platform-video/internal/api
		names=$(go test $flags -list . "$api" | grep '^Test')
		[ -z "$ffmpeg" ] || wait "$ffmpeg"
		# The tests run one after another, so a shard runs three processes at once, each with its own databases. Each takes every
		# n-th test in source order, not by name: the slow tests share files, so that spreads them.
		pids=()
		for p in 1 2 3; do
			tests=$(echo "$names" | awk -v i="$(((k - 1) * 3 + p - 1))" -v n="$((n * 3))" '(NR - 1) % n == i' | paste -sd'|')
			[ -n "$tests" ] || { echo "shard $shard, process $p selected no internal/api test"; exit 1; }
			TEST_DB_SUFFIX="${TEST_DB_SUFFIX:-}_p$p" go test $flags -run "^($tests)\$" "$api" &
			pids+=($!)
		done
		failed=
		for pid in "${pids[@]}"; do wait "$pid" || failed=1; done
		[ -z "$failed" ] || exit 1
		if [ "$k" = 1 ]; then go test $flags $(go list ./... | grep -vx "$api"); fi
	fi
fi

if e2eJob; then
	[ -z "$ffmpeg" ] || wait "$ffmpeg"
	step "Playwright and axe (web/e2e against the Go API serving web/dist), groups ${E2E_GROUPS:-all}"
	(
		cd web
		npx playwright install ${CI:+--only-shell} chromium # a no-op when the browser is present, as in CI from actions/cache
		# The runner image ships most of Chromium's system packages and the Ubuntu mirror has timed jobs out (#228), so CI
		# installs them only when Chromium cannot launch.
		if [ -n "${CI:-}" ]; then
			if node -e "require('@playwright/test').chromium.launch().then(b => b.close())"; then
				echo "Chromium launches: no system packages to install"
			else
				npx playwright install-deps chromium
			fi
		fi
		groups=${E2E_GROUPS:-}
		npm run --silent e2e -- ${groups:+--project ${groups//+/ }}
	)
fi
