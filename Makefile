# SPDX-License-Identifier: MIT
# Copyright (c) 2026 Yannic Bastian Rieger

.PHONY: test
test:
	go test -v ./...

.PHONY: fmt
fmt:
	@find . -type f -name '*.go' \
       -not -path './vendor/*' \
       -not -path './.idea/*' \
       -not -name '*.pb.go' \
       -exec gofmt -w {} +
