.PHONY: build test check install

build:
	cliamp plugins build .

test:
	go test ./...

check: test build
	cliamp plugins check mixcloud.wasm
	cliamp plugins test mixcloud.wasm

install: check
	cliamp plugins install ./mixcloud.wasm
