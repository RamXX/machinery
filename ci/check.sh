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
export GOBIN="$PWD/.bin"
go install golang.org/x/vuln/cmd/govulncheck@v1.10.0
go install github.com/zricethezav/gitleaks/v8@v8.30.1
.bin/govulncheck -version
.bin/govulncheck ./...
(cd examples/crm && ../../.bin/govulncheck ./...)
.bin/gitleaks git --redact --no-banner --log-opts=HEAD .
sh ci/linux.sh
clean
