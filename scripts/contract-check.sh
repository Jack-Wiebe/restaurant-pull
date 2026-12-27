#!/usr/bin/env bash
set -euo pipefail

root="$(cd "$(dirname "${BASH_SOURCE[0]}")/.." && pwd)"
tmp="$(mktemp -d)"
trap 'rm -rf "$tmp"' EXIT

sed "s|^output: .*|output: $tmp/generated.go|" \
  "$root/services/api/oapi-codegen.yaml" > "$tmp/oapi-codegen.yaml"

(
  cd "$root/services/api"
  go tool oapi-codegen -config "$tmp/oapi-codegen.yaml" "$root/contracts/openapi.yaml"
)

(
  cd "$root/web"
  pnpm exec openapi-typescript "$root/contracts/openapi.yaml" -o "$tmp/schema.d.ts"
)

diff -u "$root/services/api/internal/api/generated.go" "$tmp/generated.go"
diff -u "$root/web/src/lib/api/schema.d.ts" "$tmp/schema.d.ts"

echo "Generated Go and TypeScript API files match contracts/openapi.yaml."
