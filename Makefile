APP := bin/cards
DB_PATH ?= ./data/app.db

.PHONY: run build test test-race vet check backup clean docker-build docker-up docker-down

run:
	go run ./cmd/app

build:
	go build -o $(APP) ./cmd/app

docker-build:
	docker build -t cards-n-learning .

docker-up:
	docker compose up --build -d

docker-down:
	docker compose down

test:
	go test ./...

test-race:
	go test -race ./...

vet:
	go vet ./...

check: vet test test-race

backup:
	@mkdir -p backups
	@test -f "$(DB_PATH)" || (echo "database file $(DB_PATH) not found" && exit 1)
	@cp "$(DB_PATH)" "backups/app-$$(date +%Y%m%d-%H%M%S).db"
	@ls -1 backups | tail -1 | sed 's/^/backup created: backups\//'

clean:
	rm -rf bin
