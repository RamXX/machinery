#!/bin/sh
# Never adopt the developer's database. The outage test must pause only this ID.
set -eu
. ci/container.sh
docker run --cidfile "$tmp/id" --rm -d --label machinery.ci=crm \
    --cpus=2 --memory=1g --pids-limit=256 --tmpfs /var/lib/postgresql/data \
    -p 127.0.0.1::5432 -e POSTGRES_DB=crm -e POSTGRES_USER=crm_admin -e POSTGRES_PASSWORD=crm_admin \
    postgres@sha256:84962f84a57fd2e6333de040999ad81cb6497e10bbf428579955fec06c5db325 >/dev/null
id=$(cat "$tmp/id")
addr=$(docker port "$id" 5432/tcp)
case "$addr" in 127.0.0.1:*) ;; *) echo 'expected loopback database port' >&2; exit 1;; esac
i=0
until docker exec "$id" pg_isready -h 127.0.0.1 -U crm_admin -d crm >/dev/null; do
    i=$((i+1))
    if [ "$i" -ge 60 ]; then echo 'CRM database did not start' >&2; exit 1; fi
    sleep 1
done
echo "Disposable CRM database at $addr"
make -C examples/crm PG_CONTAINER="$id" PG_PORT="${addr#*:}" \
    CRM_DATABASE_URL="postgres://crm_app:crm_app@$addr/crm?sslmode=disable" \
    CRM_ADMIN_DATABASE_URL="postgres://crm_admin:crm_admin@$addr/crm?sslmode=disable" check verify
