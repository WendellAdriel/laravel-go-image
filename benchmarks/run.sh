#!/usr/bin/env bash
# Benchmarks this package against Intervention Image on PHP, three runs of
# each side, and redraws the charts in art/ from each operation's median.
# Needs Go, PHP with GD, and Composer.
set -euo pipefail

cd "$(dirname "$0")"
inputs="$(mktemp -d)"
trap 'rm -rf "$inputs"' EXIT

go run . prepare "$inputs"
composer install --quiet --working-dir=php
for run in 1 2 3; do
  go run . run "$inputs" >"$inputs/go-$run.json"
  php -d memory_limit=1G php/bench.php "$inputs" >"$inputs/php-$run.json"
done
go run . chart "$inputs/go-*.json" "$inputs/php-*.json" ../art
