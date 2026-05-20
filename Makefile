.PHONY: all build generate run-simulate run-ebpf frontend-build frontend-dev docker-build docker-up clean

all: generate build

generate:
	cd backend && go generate ./...

build: generate
	cd backend && go build -o db-audit .

run-simulate: build
	cd backend && ./db-audit --mode=simulate

run-ebpf: build
	sudo cd backend && ./db-audit --mode=ebpf

frontend-dev:
	cd frontend && npm run dev

frontend-build:
	cd frontend && npm run build

docker-build:
	docker build -t db-audit .

docker-up:
	docker-compose up -d

docker-down:
	docker-compose down

clean:
	rm -f backend/db-audit
	rm -rf frontend/dist
