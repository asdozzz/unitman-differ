IMAGE ?= ghcr.io/asdozzz/unitman-differ
TAG ?= latest
PLATFORMS ?= linux/amd64,linux/arm64

.DEFAULT_GOAL := help
.PHONY: help build login push test

help:
	@echo "Unitman Differ"
	@echo ""
	@echo "  make build      Собрать $(IMAGE):$(TAG) локально"
	@echo "  make login      Войти в ghcr.io (нужны GHCR_USER и GHCR_TOKEN)"
	@echo "  make push       Собрать и запушить $(IMAGE):$(TAG) для $(PLATFORMS)"
	@echo "  make test       Запустить go test ./... и go vet ./..."
	@echo ""
	@echo "Переменные: IMAGE=$(IMAGE) TAG=$(TAG) PLATFORMS=$(PLATFORMS)"
	@echo "Пример: TAG=v1.2.3 make push"

build:
	docker build -t "$(IMAGE):$(TAG)" .

login:
	@test -n "$$GHCR_USER" || { echo "Не задан GHCR_USER (имя пользователя GitHub)" >&2; exit 1; }
	@test -n "$$GHCR_TOKEN" || { echo "Не задан GHCR_TOKEN (PAT с правом write:packages)" >&2; exit 1; }
	@printf '%s' "$$GHCR_TOKEN" | docker login ghcr.io -u "$$GHCR_USER" --password-stdin

push:
	docker buildx build \
		--platform "$(PLATFORMS)" \
		--tag "$(IMAGE):$(TAG)" \
		--push \
		.

test:
	go test ./...
	go vet ./...
