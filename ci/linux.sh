#!/bin/sh
# Never ask Dagger to provision, find or garbage-collect engines on this daemon.
set -eu
engine=registry.dagger.io/engine@sha256:9d95178c4495e08fa68a55cab610ff35a855cca13a19c3a77f3628c2ceb96da9
golang=golang@sha256:3e9fdd830830e9c6005d172aefd8a14aa1fd193c9975c6cb244b7810173f6d1a
. ci/container.sh
mkdir "$tmp/src"
git archive HEAD go.mod go.sum cmd internal pkg 'e2e/*.go' examples/crm >"$tmp/src.tar"
tar -xf "$tmp/src.tar" -C "$tmp/src"
docker run --cidfile "$tmp/id" --rm -d --privileged --cgroupns=private \
    --cpus=3 --memory=4g --pids-limit=1024 --label machinery.ci=linux \
    -e DAGGER_NO_ANALYTICS=1 "$engine" >/dev/null
cd "$tmp"
env -i PATH="$PATH" HOME="$tmp" DOCKER_HOST="$endpoint" DAGGER_NO_ANALYTICS=1 DAGGER_NO_NAG=1 DAGGER_NO_UPDATE_CHECK=1 \
    dagger api call -M --engine="container+docker://$(cat id)" --progress=plain \
    container from --address="$golang" with-directory --path=/src --source=src with-workdir --path=/src \
    with-exec --args=sh,-ec,'go build ./... && go vet ./... && cd examples/crm && go build ./... && go vet ./... && go version' stdout
