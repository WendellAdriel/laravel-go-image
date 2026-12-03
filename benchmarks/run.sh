#!/usr/bin/env bash
# Benchmarks this package against Intervention Image on PHP and redraws the
# charts in art/. Needs Go, PHP with GD, and Composer.
set -euo pipefail

cd "$(dirname "$0")"
inputs="$(mktemp -d)"
trap 'rm -rf "$inputs"' EXIT

go run . prepare "$inputs"
go run . run "$inputs" >"$inputs/go.json"
composer install --quiet --working-dir=php
php -d memory_limit=1G php/bench.php "$inputs" >"$inputs/php.json"
go run . chart "$inputs/go.json" "$inputs/php.json" ../art
