.PHONY: all build rebuild install clean test test-cover vet lint fmt format fmt-check check \
	smoke run help version env cross-build release-dry update-deps

# 裸跑 `make` 不再沉默地只 build，而是先看到所有可用命令。
.DEFAULT_GOAL := help

MAIN_PATH  := ./cmd/weep
BUILD_PATH := build
APP_NAME   := weep

# GO 可被外部覆盖（如 CI 里用 pinned 工具链：make test GO=go1.22.5）。
GO      ?= go
GOFLAGS ?=

VERSION := $(shell git describe --tags --always --dirty 2>/dev/null || echo dev)
LDFLAGS := -X github.com/NezhaCyber/weep/internal/constants.BuildVersion=$(VERSION)

C_RESET := \033[0m
C_CYAN  := \033[36m
C_GREEN := \033[32m
C_RED   := \033[31m
C_GRAY  := \033[90m

all: build

# ---------------------------------------------------------------- 构建

build:
	@set -e; \
	start=$$(date +%s); \
	mkdir -p $(BUILD_PATH); \
	$(GO) build -trimpath -ldflags "$(LDFLAGS)" -o $(BUILD_PATH)/$(APP_NAME) $(MAIN_PATH); \
	size=$$(wc -c < "$(BUILD_PATH)/$(APP_NAME)" | tr -d ' '); \
	elapsed=$$(( $$(date +%s) - start )); \
	printf "  $(C_GREEN)✓$(C_RESET) %s  $(C_GRAY)%s · %s bytes · %ds$(C_RESET)\n" "$(BUILD_PATH)/$(APP_NAME)" "$(VERSION)" "$$size" "$$elapsed"

# 改完代码想确认产物干净时用：先清缓存再构建，不背历史包袱。
rebuild: clean build

install:
	$(GO) install -trimpath -ldflags "$(LDFLAGS)" $(MAIN_PATH)
	@printf "  $(C_GREEN)✓$(C_RESET) installed %s ($(VERSION)) → $$($(GO) env GOPATH)/bin\n" "$(APP_NAME)"

clean:
	@rm -rf $(BUILD_PATH)
	@printf "  $(C_GREEN)✓$(C_RESET) cleaned $(BUILD_PATH)\n"

# ---------------------------------------------------------------- 质量

fmt format:
	@$(GO) fmt ./...
	@printf "  $(C_GREEN)✓$(C_RESET) gofmt\n"

fmt-check:
	@unformatted="$$(gofmt -l .)"; \
	if [ -n "$$unformatted" ]; then \
		printf "  $(C_RED)✗$(C_RESET) 以下文件未格式化:\n%s\n" "$$unformatted"; \
		exit 1; \
	fi; \
	printf "  $(C_GREEN)✓$(C_RESET) gofmt clean\n"

vet:
	@$(GO) vet ./...
	@printf "  $(C_GREEN)✓$(C_RESET) go vet\n"

lint: fmt-check vet

test:
	@$(GO) test -count=1 -timeout 120s ./...

test-cover:
	@$(GO) test -count=1 -coverprofile=coverage.out ./...
	@$(GO) tool cover -func=coverage.out | tail -1

check: fmt-check vet test

# ---------------------------------------------------------------- 端到端

smoke: build
	@./tests/cli_smoke.sh ./$(BUILD_PATH)/$(APP_NAME)

# 本地试跑：make run ARGS="search test@example.com -n 5"
run:
	@$(GO) run $(MAIN_PATH) $(ARGS)

# ---------------------------------------------------------------- 交叉编译

cross-build:
	@set -e; \
	for target in \
		darwin/amd64 darwin/arm64 \
		linux/amd64 linux/arm64 linux/arm \
		windows/amd64 windows/arm64 \
		android/arm64 \
		freebsd/amd64; do \
		os="$${target%/*}"; arch="$${target#*/}"; \
		printf "  $(C_GRAY)→$(C_RESET) %s/%s\n" "$$os" "$$arch"; \
		CGO_ENABLED=0 GOOS="$$os" GOARCH="$$arch" \
			$(GO) build -trimpath -o /dev/null $(MAIN_PATH); \
	done; \
	printf "  $(C_GREEN)✓$(C_RESET) 9 个平台全部编译通过\n"

# 校验发布资产命名与 update 的期望一致（不发包，只打印）。
release-dry:
	@printf "  %s_%s_%s_%s.tar.gz\n" "$(APP_NAME)" "$$(echo $(VERSION) | sed 's/^v//')" "$$($(GO) env GOOS)" "$$($(GO) env GOARCH)"

# ---------------------------------------------------------------- 信息

version:
	@$(GO) run $(MAIN_PATH) version

env:
	@printf "  GO      = %s\n" "$$($(GO) version)"
	@printf "  VERSION = %s\n" "$(VERSION)"
	@printf "  GOOS    = %s\n" "$$($(GO) env GOOS)"
	@printf "  GOARCH  = %s\n" "$$($(GO) env GOARCH)"

# ---------------------------------------------------------------- 帮助

help:
	@printf "\n  $(C_CYAN)%s$(C_RESET) $(C_GRAY)· COMBO 泄露检索（Go 重写版）$(C_RESET)\n\n" "$(APP_NAME)"
	@printf "  $(C_CYAN)用法$(C_RESET)\n"
	@printf "    make <目标> [GO=go1.22.5] [ARGS=\"...\"]\n\n"
	@printf "  $(C_CYAN)构建$(C_RESET)\n"
	@printf "    %-18s %s\n" "build" "编译到 $(BUILD_PATH)/$(APP_NAME)"
	@printf "    %-18s %s\n" "rebuild" "clean + build"
	@printf "    %-18s %s\n" "install" "go install 到 GOPATH/bin"
	@printf "    %-18s %s\n" "clean" "删除 build 目录"
	@printf "    %-18s %s\n" "cross-build" "9 个平台交叉编译检查"
	@printf "\n  $(C_CYAN)质量$(C_RESET)\n"
	@printf "    %-18s %s\n" "fmt / format" "gofmt -w"
	@printf "    %-18s %s\n" "fmt-check" "gofmt 检查（CI 用）"
	@printf "    %-18s %s\n" "vet" "go vet"
	@printf "    %-18s %s\n" "lint" "fmt-check + vet"
	@printf "    %-18s %s\n" "test" "go test ./..."
	@printf "    %-18s %s\n" "test-cover" "覆盖率统计"
	@printf "    %-18s %s\n" "check" "fmt-check + vet + test"
	@printf "\n  $(C_CYAN)端到端$(C_RESET)\n"
	@printf "    %-18s %s\n" "smoke" "build + tests/cli_smoke.sh"
	@printf "    %-18s %s\n" "run" "go run（ARGS 传参）"
	@printf "\n  $(C_CYAN)信息$(C_RESET)\n"
	@printf "    %-18s %s\n" "version" "打印二进制版本"
	@printf "    %-18s %s\n" "env" "Go 与目标平台"
	@printf "    %-18s %s\n" "release-dry" "打印发布资产名"
	@printf "\n  示例: make run ARGS=\"search test@example.com -n 5\"\n\n"
