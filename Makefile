.PHONY: generate generate-sql format lint test test-integration

generate: generate-sql

generate-sql:
	sqlc generate

format:
	gofmt -s -w .

lint:
	go vet ./...
	golangci-lint run

test:
	go test ./... -v

test-integration:
	go test -tags=integration ./... -count=1 -v -timeout=15m
