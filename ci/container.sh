# Sourced by the two single-container jobs. Capture the endpoint once, before
# the run, so a context change cannot redirect cleanup to another daemon.
endpoint=${DOCKER_HOST:-$(docker context inspect --format '{{.Endpoints.docker.Host}}')}
case "$endpoint" in unix://*) ;; *) echo 'CI needs a local Docker socket' >&2; exit 1;; esac
unset DOCKER_CONTEXT
export DOCKER_HOST="$endpoint"
tmp=$(mktemp -d)
cleanup() {
    if [ -s "$tmp/id" ]; then docker rm -fv "$(cat "$tmp/id")" >/dev/null; fi
    rm -rf "$tmp"
}
trap cleanup EXIT
trap 'exit 1' HUP INT TERM
