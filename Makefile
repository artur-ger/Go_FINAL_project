.PHONY: proto test cover race compose ping

proto:
	buf generate

test:
	go test ./... -count=1 -coverprofile=cover.out

race:
	go test ./internal/ledger ./internal/domain ./internal/gateway -race -count=1

cover: test
	go tool cover -func=cover.out

compose:
	docker compose up --build

ping:
	curl -sS http://localhost:18080/ping
