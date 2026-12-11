# Build, test and package the OpenPrintTag extension.
#
#   make core      fetch the pinned Prusa Connect checkout into .core/ and build its packages
#   make check     Go vet and tests, the UI's types and build
#   make ui-build  the browser bundle into ui/dist (what the marketplace builder runs)
#   make release   the release directory in release/, for a manual install
#
# Until the Prusa Connect SDK and the @prusa npm packages are published, both
# halves build against a checkout of Prusa Connect at CORE_REF. Keep it equal to
# core-ref in ../.github/workflows/release.yml and to require.core in module.yaml.

CORE_REPO ?= https://github.com/prusa3d/prusa-connect.git
CORE_REF ?= v0.1.0-beta.3
CORE := .core

NAME := $(shell sed -n 's/^name:[[:space:]]*//p' module.yaml | head -1)
PLATFORMS := linux_arm64 linux_amd64 windows_amd64
RELEASE := release
export CI ?= true

.PHONY: core check go-check ui-check ui-build release

$(CORE)/.git:
	git -c advice.detachedHead=false clone --quiet --depth 1 --branch $(CORE_REF) $(CORE_REPO) $(CORE)

$(CORE)/packages/svelte/dist/build/module.js: | $(CORE)/.git
	cd $(CORE)/packages/svelte && pnpm install --frozen-lockfile
	cd $(CORE)/packages/svelte && pnpm run build

$(CORE)/packages/typescript/dist/index.js: | $(CORE)/.git
	cd $(CORE)/packages/typescript && pnpm install --frozen-lockfile
	cd $(CORE)/packages/typescript && pnpm run build

core: $(CORE)/packages/svelte/dist/build/module.js $(CORE)/packages/typescript/dist/index.js

ui/node_modules/.modules.yaml: ui/package.json ui/pnpm-lock.yaml | core
	cd ui && pnpm install --frozen-lockfile

check: go-check ui-check

go-check: | $(CORE)/.git
	go vet ./...
	go test ./...

ui-check: ui/node_modules/.modules.yaml
	cd ui && pnpm run check:svelte
	cd ui && pnpm run build

ui-build: ui/node_modules/.modules.yaml
	cd ui && pnpm run build

# ui/dist is already the release layout: module.yaml at its root and the bundle
# under ui/. The marketplace builder builds the binaries itself; this target is
# for installing by hand with `prusa-connect module add ... -from release`.
release: ui-build
	mkdir -p $(RELEASE)
	cp -R ui/dist/. $(RELEASE)/
	cp LICENSE README.md CHANGELOG.md $(RELEASE)/
	@for platform in $(PLATFORMS); do \
		goos=$${platform%%_*}; goarch=$${platform#*_}; \
		binary=$(NAME)_$$platform; [ $$goos = windows ] && binary=$$binary.exe; \
		echo "building $$binary"; \
		CGO_ENABLED=0 GOOS=$$goos GOARCH=$$goarch go build -trimpath -ldflags='-s -w' -o $(RELEASE)/$$binary . || exit 1; \
	done
