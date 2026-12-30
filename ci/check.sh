#!/bin/sh
set -eu
[ "$(git rev-parse --is-shallow-repository)" = false ] || { echo 'CI needs full Git history' >&2; exit 1; }
head=$(git rev-parse HEAD)
clean() {
    changes=$(git status --porcelain --untracked-files=all)
    if [ -n "$changes" ] || [ "$head" != "$(git rev-parse HEAD)" ]; then
        echo 'CI needs one clean commit. Commit the changes and retry.' >&2
        exit 1
    fi
}
clean
make check
(cd examples/crm && go vet ./...)
helpers=$(node ci/tools.cjs ci-install)
"$helpers/govulncheck" -version
"$helpers/govulncheck" ./...
(cd examples/crm && "$helpers/govulncheck" ./...)
"$helpers/gitleaks" git --redact --no-banner --log-opts=HEAD .
sh ci/linux.sh
clean
