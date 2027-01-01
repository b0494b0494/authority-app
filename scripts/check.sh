#!/bin/sh
# The feedback loop: run this after every change. It is deliberately light on CPU.
#   scripts/check.sh          format, vet, tests, offline evals, typecheck
#   scripts/check.sh --full   the above plus vulnerability and secret scans (needs network)
set -eu
cd "$(dirname "$0")/.."
export GOMAXPROCS="${GOMAXPROCS:-2}"

echo "== backend"
(
  cd backend
  unformatted=$(gofmt -l .)
  [ -z "$unformatted" ] || { echo "gofmt needed: $unformatted"; exit 1; }
  go vet ./...
  go test -p 2 ./...
)

echo "== frontend"
(cd frontend && npm run -s typecheck)

if [ "${1:-}" = "--full" ]; then
  echo "== vulnerabilities and secrets"
  (cd backend && govulncheck ./...)
  (cd frontend && npm audit --audit-level=moderate)
  gitleaks git --redact .
fi
echo "ok"
