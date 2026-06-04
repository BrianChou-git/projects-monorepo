#!/bin/sh
set -e
echo "Running migrations..."
./goose -dir ./migrations postgres "$DATABASE_URL" up || echo "(no migrations yet)"
echo "Starting server..."
exec ./server
