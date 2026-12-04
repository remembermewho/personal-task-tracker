#!/usr/bin/env bash
set -euo pipefail

cd "$(dirname "$0")/.."

set -a
. ./.env
set +a

mkdir -p backups
file="backups/tracker-$(date +%Y%m%d-%H%M%S).sql.gz"
tmp="$file.part"

docker compose exec -T postgres pg_dump -U "$POSTGRES_USER" -d "$POSTGRES_DB" --no-owner --clean --if-exists | gzip > "$tmp"
mv "$tmp" "$file"

find backups -name 'tracker-*.sql.gz' -type f -mmin +10080 -delete
find backups -name '*.part' -type f -mmin +60 -delete

echo "$file"
