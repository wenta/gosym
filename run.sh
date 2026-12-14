#!/usr/bin/env sh
set -eu
cd "$(dirname "$0")"
export GOTOOLCHAIN=local GOPROXY=off GOSUMDB=off
build() { mkdir -p bin; CGO_ENABLED=0 go build -trimpath -o bin/gosym ./cmd/gosym; }
check() { files=$(gofmt -l .); if [ -n "$files" ]; then printf 'Unformatted files:\n%s\n' "$files"; exit 1; fi; CGO_ENABLED=0 go test ./...; CGO_ENABLED=0 go vet ./...; }
demo() { ./bin/gosym diff 'sin(x^2)+x^3' x; ./bin/gosym expand '(x+1)^5'; ./bin/gosym roots-q 'x^2-4' x; ./bin/gosym gcd 'x^4-1' 'x^2-1' x; }
case "${1:-all}" in
 all) check; build; demo; test "$(./bin/gosym version)" = '0.0.1'; test "$(./bin/gosym roots-q 'x^2-4' x)" = '{-2, 2}' ;;
 test) CGO_ENABLED=0 go test ./...;;
 race) go test -race ./...;;
 fuzz) CGO_ENABLED=0 go test -run='^$' -fuzz=FuzzParseRoundtrip -fuzztime="${FUZZTIME:-10s}" -parallel=2;;
 bench) CGO_ENABLED=0 go test -run='^$' -bench=. -benchmem;;
 build) build;;
 demo) build; demo;;
 cross) mkdir -p bin/cross; for target in darwin/arm64 darwin/amd64 linux/amd64 linux/arm64 windows/amd64 js/wasm; do os=${target%/*}; arch=${target#*/}; ext=; case "$os" in windows) ext=.exe;; js) ext=.wasm;; esac; CGO_ENABLED=0 GOOS="$os" GOARCH="$arch" go build -trimpath -o "bin/cross/gosym-$os-$arch$ext" ./cmd/gosym; done;;
 *) echo 'Usage: ./run.sh [all|test|race|fuzz|bench|build|demo|cross]' >&2; exit 2;;
esac
