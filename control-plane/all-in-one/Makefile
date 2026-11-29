# SPDX-FileCopyrightText: Copyright (c) 2026 NVIDIA CORPORATION & AFFILIATES. All rights reserved.
# SPDX-License-Identifier: Apache-2.0

GO ?= go
NPM ?= npm
BINARY ?= runai

.PHONY: build build-frontend
build: build-frontend
	$(GO) build -tags runai_frontend -o "$(BINARY)" .

build-frontend:
	cd ../frontend && $(NPM) ci && $(NPM) run build
	mkdir -p frontend-dist
	rsync -a --delete ../frontend/dist/frontend/ frontend-dist/
