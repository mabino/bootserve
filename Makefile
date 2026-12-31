.PHONY: build check test smoke
build:
	@mkdir -p build
	go build -trimpath -o build/control .
	CGO_ENABLED=0 GOOS=linux go build -trimpath -o build/bootserved .
test:
	@set -e; log=$$(mktemp); trap 'rm -f "$$log"' EXIT; \
	go test -count=1 -v ./... >"$$log" 2>&1 || { cat "$$log"; exit 1; }; \
	cat "$$log"; grep -q '^--- PASS:' "$$log"
check: build test
	test -z "$$(gofmt -l *.go)"
	go vet ./...
	shellcheck -x -s bash bootserve runtime/*.sh tests/*.sh
	bash tests/cli.sh
smoke: build
	sudo bash tests/network.sh
