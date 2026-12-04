-include .env
export

DEV_COMPOSE := docker compose -f docker-compose.dev.yml
TEST_DATABASE_URL ?= $(DATABASE_URL)

.PHONY: dev-db dev-backend dev-frontend test lint build up down logs backup

dev-db:
	$(DEV_COMPOSE) up -d --wait

dev-backend:
	cd backend && go run ./cmd/server

dev-frontend:
	cd frontend && npm install && npm run dev

test:
	cd backend && TEST_DATABASE_URL="$(TEST_DATABASE_URL)" go test ./...

lint:
	cd backend && go vet ./... && test -z "$$(gofmt -l .)"
	cd frontend && npm run lint

build:
	cd backend && go build -o bin/server ./cmd/server
	cd frontend && npm run build

up:
	docker compose up -d --build

down:
	docker compose down

logs:
	docker compose logs -f --tail=200

backup:
	./deploy/backup.sh
