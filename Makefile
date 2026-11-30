.PHONY: ci gate test test-e2e build generate-config-examples check-config-examples
ci: test build check-config-examples

gate:
	@$(MAKE) -j2 --output-sync=target ci test-e2e

test:
	go test ./...
	go vet ./...

test-e2e:
	./e2e/run.sh $(ARGS)

build:
	go build ./...

generate-config-examples:
	go run ./cmd/breezewiki -example-config ini > config.example.ini
	go run ./cmd/breezewiki -example-config env > .env.example

check-config-examples:
	go run ./cmd/breezewiki -example-config ini | diff -u config.example.ini -
	go run ./cmd/breezewiki -example-config env | diff -u .env.example -
