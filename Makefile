# SPDX-License-Identifier: MIT
# Copyright (c) 2026 Yannic Bastian Rieger

V1_EXPECTED_IMAGE=./v1/testdata/expected.tar.zst

generate: $(V1_EXPECTED_IMAGE)

.PHONY: test
test: generate
	go test -v ./...

.PHONY: fmt
fmt:
	@find . -type f -name '*.go' \
       -not -path './vendor/*' \
       -not -path './.idea/*' \
       -not -name '*.pb.go' \
       -exec gofmt -w {} +

$(V1_EXPECTED_IMAGE):
	@./scripts/create-image-artifact.sh --created 2026-12-30T14:11:20Z \
		--root-dir ./v1/testdata/dir \
		--platform paper \
		--cmd java --cmd -jar --cmd paper-26.3-278.jar --cmd --nogui \
		--version 26.3-278 \
		--label env=dev \
		--tag blabla \
		--created-by test \
		--out ./v1/testdata/expected.tar.zst