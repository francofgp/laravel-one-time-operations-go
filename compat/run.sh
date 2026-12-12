#!/usr/bin/env bash
# Checks that a Laravel PHP application with timokoerber/laravel-one-time-operations
# and the Laravel for Go application in compat/goapp can share one database, in
# both directions: each skips the migration and the operations the other ran,
# and reads the other's rows.
#
# Usage: DB=sqlite|mysql|postgres compat/run.sh
#
#   DB_HOST, DB_PORT, DB_USERNAME, DB_PASSWORD  the server, for mysql and postgres
#   PHP_APP                                     an existing Laravel app to reuse
#   COMPOSER                                    how to run Composer (default: composer)
#   PHP_PACKAGE_VERSION                         default: 1.4.6
set -euo pipefail

DB=${DB:?set DB to sqlite, mysql or postgres}
ROOT=$(cd "$(dirname "$0")/.." && pwd)
WORK=$(mktemp -d)
if command -v cygpath >/dev/null; then WORK=$(cygpath -m "$WORK"); fi # Windows: paths PHP and Go understand
COMPOSER=${COMPOSER:-composer}
PHP_PACKAGE_VERSION=${PHP_PACKAGE_VERSION:-1.4.6}
BACKFILL=2026_12_12_010409_backfill_slugs
NOTIFY=2026_12_12_010411_notify_users
PHP_ONLY=2026_12_12_020000_php_only
failures=0

step() { printf '\n== %s\n' "$*"; }
expect() { # expect <description> <output> <grep pattern>...
	local description=$1 output=$2
	shift 2
	local line
	line=$(printf '%s\n' "$output" | grep -- "$1" || true)
	for pattern in "${@:2}"; do line=$(printf '%s\n' "$line" | grep -- "$pattern" || true); done
	if [ -n "$line" ]; then echo "ok: $description"; else echo "FAIL: $description"; failures=$((failures + 1)); fi
}
refute() { # refute <description> <output> <grep pattern>
	if printf '%s\n' "$2" | grep -q -- "$3"; then echo "FAIL: $1"; failures=$((failures + 1)); else echo "ok: $1"; fi
}

step "Go application"
GOAPP="$WORK/goapp"
go -C "$ROOT/compat/goapp" build -o "$GOAPP" .

step "PHP application"
if [ -n "${PHP_APP:-}" ]; then
	APP=$PHP_APP
else
	APP="$WORK/php-app"
	$COMPOSER create-project laravel/laravel "$APP" --prefer-dist --no-interaction --no-progress --no-scripts >/dev/null
	(cd "$APP" && cp .env.example .env && php artisan key:generate --no-interaction >/dev/null)
	(cd "$APP" && $COMPOSER require "timokoerber/laravel-one-time-operations:$PHP_PACKAGE_VERSION" --no-interaction --no-progress >/dev/null)
fi
mkdir -p "$APP/operations"
rm -f "$APP"/operations/*.php
for name in "$BACKFILL" "$PHP_ONLY"; do
	cat >"$APP/operations/$name.php" <<PHP
<?php

use Illuminate\Support\Facades\Log;
use TimoKoerber\LaravelOneTimeOperations\OneTimeOperation;

return new class extends OneTimeOperation
{
    protected bool \$async = false;

    public function process(): void
    {
        Log::info('PHP ran $name');
    }
};
PHP
done

create_database() { # create_database <name>; prints the Go DATABASE_URL and sets PHP_ENV
	local name=$1
	case $DB in
	sqlite)
		local file="$WORK/$name.sqlite"
		: >"$file"
		PHP_ENV=(DB_CONNECTION=sqlite "DB_DATABASE=$file")
		GO_URL="sqlite:$file"
		;;
	mysql)
		php -r "\$pdo = new PDO('mysql:host=$DB_HOST;port=$DB_PORT', '$DB_USERNAME', '$DB_PASSWORD'); \$pdo->exec('DROP DATABASE IF EXISTS $name'); \$pdo->exec('CREATE DATABASE $name');"
		PHP_ENV=(DB_CONNECTION=mysql "DB_HOST=$DB_HOST" "DB_PORT=$DB_PORT" "DB_DATABASE=$name" "DB_USERNAME=$DB_USERNAME" "DB_PASSWORD=$DB_PASSWORD")
		GO_URL="mysql://$DB_USERNAME:$DB_PASSWORD@$DB_HOST:$DB_PORT/$name"
		;;
	postgres)
		php -r "\$pdo = new PDO('pgsql:host=$DB_HOST;port=$DB_PORT;dbname=postgres', '$DB_USERNAME', '$DB_PASSWORD'); \$pdo->exec('DROP DATABASE IF EXISTS $name'); \$pdo->exec('CREATE DATABASE $name');"
		PHP_ENV=(DB_CONNECTION=pgsql "DB_HOST=$DB_HOST" "DB_PORT=$DB_PORT" "DB_DATABASE=$name" "DB_USERNAME=$DB_USERNAME" "DB_PASSWORD=$DB_PASSWORD")
		GO_URL="postgres://$DB_USERNAME:$DB_PASSWORD@$DB_HOST:$DB_PORT/$name?sslmode=disable"
		;;
	*)
		echo "unknown DB $DB" >&2
		exit 2
		;;
	esac
}

php_artisan() { (cd "$APP" && env "${PHP_ENV[@]}" QUEUE_CONNECTION=sync CACHE_STORE=array php artisan "$@" --no-interaction 2>&1); }
go_app() { (cd "$WORK" && env APP_ENV=local "DATABASE_URL=$GO_URL" QUEUE_CONNECTION=sync CACHE_STORE=memory "$GOAPP" "$@" 2>&1); }

step "PHP first: PHP creates the database and runs $BACKFILL, then Go joins"
create_database onetime_php_first
php_artisan migrate --force >/dev/null
out=$(php_artisan operations:process "$BACKFILL")
expect "PHP runs $BACKFILL" "$out" "$BACKFILL" DONE
out=$(go_app migrate)
expect "Go skips the migration PHP ran" "$out" "No pending migrations"
out=$(go_app operations:show)
expect "Go reads PHP's row for $BACKFILL" "$out" "$BACKFILL" PROCESSED
expect "Go lists $NOTIFY as pending" "$out" "$NOTIFY" PENDING
out=$(go_app operations:process)
expect "Go runs $NOTIFY" "$out" "$NOTIFY" DONE
refute "Go doesn't run $BACKFILL again" "$out" "$BACKFILL DONE"
out=$(php_artisan operations:show)
expect "PHP reads Go's row for $NOTIFY" "$out" "$NOTIFY" DISPOSED
expect "PHP still has $BACKFILL processed" "$out" "$BACKFILL" PROCESSED
expect "PHP still has $PHP_ONLY pending" "$out" "$PHP_ONLY" PENDING

step "Go first: Go creates the database and runs $BACKFILL, then PHP joins"
create_database onetime_go_first
out=$(go_app migrate)
expect "Go runs the migration" "$out" "2023_02_28_000000_create_one_time_operations_table"
out=$(go_app operations:process "$BACKFILL")
expect "Go runs $BACKFILL" "$out" "$BACKFILL" DONE
out=$(php_artisan migrate --force)
refute "PHP skips the migration Go ran" "$out" "create_one_time_operations_table"
out=$(php_artisan operations:process)
expect "PHP runs $PHP_ONLY" "$out" "$PHP_ONLY" DONE
refute "PHP doesn't run $BACKFILL again" "$out" "$BACKFILL"
out=$(go_app operations:show)
expect "Go reads PHP's row for $PHP_ONLY" "$out" "$PHP_ONLY" DISPOSED
expect "Go still has $BACKFILL processed" "$out" "$BACKFILL" PROCESSED
expect "Go still has $NOTIFY pending" "$out" "$NOTIFY" PENDING

if [ "$failures" -gt 0 ]; then
	printf '\n%d check(s) failed on %s\n' "$failures" "$DB"
	exit 1
fi
printf '\nEvery check passed on %s\n' "$DB"
