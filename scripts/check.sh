#!/usr/bin/env bash
# The one quality gate, run by CI and by developers. `scripts/check.sh fast` skips Docker and
# PostgreSQL; the pre-commit hook uses it. CI runs `go` and `web` as parallel jobs; no argument runs everything.
set -euo pipefail
cd "$(dirname "$0")/.."
command -v go >/dev/null || PATH="/c/Program Files/Go/bin:$PATH" # Windows shells opened before the Go install
export MSYS_NO_PATHCONV=1                                          # Git Bash: keep docker -v/-w paths as written

step() { printf '\n== %s\n' "$1"; }

step gofmt
unformatted=$(git ls-files -z '*.go' | xargs -0 gofmt -l) # tracked files only: agent worktrees under .claude/ are not ours
[ -z "$unformatted" ] || { echo "$unformatted"; exit 1; }

step "docs are English"
# Indonesian function words appear only in Indonesian prose; quoted UI copy (nouns, labels) passes.
if git ls-files -z '*.md' | xargs -0 grep -nwiE 'yang|dan|untuk|dengan|tidak|adalah'; then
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

mode=${1:-all}
[ "$mode" = fast ] && exit 0
goJob() { [ "$mode" != web ]; }  # the steps the go job runs
webJob() { [ "$mode" != go ]; } # the steps the web job runs

if goJob; then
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

if webJob; then
	step "web dependencies"
	(cd web && npm ci --no-audit --no-fund)

	step "generated API client matches api/openapi.yaml"
	(cd web && npm run --silent gen:api)
	git diff --exit-code -- web/src/api/schema.d.ts ||
		{ echo "web/src/api/schema.d.ts drifted from api/openapi.yaml: commit the regenerated file."; exit 1; }

	step "web: TypeScript strict, ESLint, Vitest, Vite build"
	(cd web && npm run --silent typecheck && npm run --silent lint && npm run --silent test && npm run --silent build)
fi

export TEST_DATABASE_URL="${TEST_DATABASE_URL:-postgres://platform:platform@127.0.0.1:5432/platform_test?sslmode=disable}"
if goJob; then
	step "go test"
	# Local default: internal/api takes over the 10 min go test default when several agents share one PostgreSQL; CI sets its own flags.
	go test ${GOTESTFLAGS:--timeout 45m} ./...
fi

if webJob; then
	step "Playwright and axe (web/e2e against the Go API serving web/dist)"
	# CI sets PLAYWRIGHT_INSTALL_FLAGS=--with-deps to add the system libraries Chromium needs.
	(cd web && npx playwright install ${PLAYWRIGHT_INSTALL_FLAGS:-} chromium && npm run --silent e2e)
fi
