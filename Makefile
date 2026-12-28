GO ?= go
BINARY ?= bin/trip-service

PROTOC ?= protoc
LOCAL_BIN := $(CURDIR)/bin

PROTOC_GEN_GO := $(LOCAL_BIN)/protoc-gen-go
PROTOC_GEN_GO_GRPC := $(LOCAL_BIN)/protoc-gen-go-grpc

GO_BIN := $(shell $(GO) env GOBIN)
ifeq ($(strip $(GO_BIN)),)
GO_BIN := $(shell $(GO) env GOPATH)/bin
endif

export PATH := $(GO_BIN):$(PATH)

# Читаем переменные из .env файла
include .env
export $(shell grep -v '^#' .env | cut -d= -f1)

.PHONY: install generate build run migrate migrate-down test lint help

install: ## Скачать зависимости и установить инструменты
	$(GO) mod download

generate: proto-tools ## Вся кодогенерация: OpenAPI, mocks, protobuf
	$(GO) tool oapi-codegen \
		-generate types,chi-server \
		-package api \
		-o api/api.gen.go \
		contracts/openapi/trip-service.openapi.yaml
	$(GO) tool oapi-codegen \
		-generate types \
		-package pushapi \
		-o api/push/api.gen.go \
		contracts/openapi/push-service.openapi.yaml
	$(GO) generate ./...

	mkdir -p internal/generated

	$(PROTOC) \
		--plugin=protoc-gen-go=$(abspath $(PROTOC_GEN_GO)) \
		--plugin=protoc-gen-go-grpc=$(abspath $(PROTOC_GEN_GO_GRPC)) \
		--go_out=internal/generated --go_opt=paths=source_relative \
		--go-grpc_out=internal/generated --go-grpc_opt=paths=source_relative \
		-I contracts/proto \
		contracts/proto/trip/v1/trip_service.proto \
		contracts/proto/push/v1/push.proto

build: ## Собрать исполняемый файл
	$(GO) build -trimpath -o $(BINARY) ./cmd/service

run: ## Запустить сервис локально
	$(GO) run ./cmd/service

migrate: ## Накатить миграции на базу данных
	$(GO) tool goose -dir migrations postgres "$(DATABASE_URL)" up

migrate-down: ## Откатить последнюю миграцию
	$(GO) tool goose -dir migrations postgres "$(DATABASE_URL)" down

test: ## Запустить тесты и сформировать HTML-отчет покрытия
	$(GO) test -race -coverprofile=coverage.out ./...
	$(GO) tool cover -func=coverage.out
	$(GO) tool cover -html=coverage.out -o coverage.html

test-integration:
	$(GO) test -tags=integration -race ./...

lint: ## Запустить линтер
	golangci-lint run ./...

format: ## Отформатировать код
	golangci-lint fmt ./...

check: ## Проверить go.mod и форматирование
	$(GO) mod tidy -diff
	$(GO) fmt ./...

psql: ## Подключиться к базе данных через интерактивную консоль psql
	psql "$(DATABASE_URL)"

install-tools:
	$(GO) install tool


.PHONY: proto-tools

proto-tools:
	mkdir -p $(LOCAL_BIN)
	$(GO) build -o $(PROTOC_GEN_GO) google.golang.org/protobuf/cmd/protoc-gen-go
	$(GO) build -o $(PROTOC_GEN_GO_GRPC) google.golang.org/grpc/cmd/protoc-gen-go-grpc