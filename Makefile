VERSION := 1.1.0
NAME := ftpbridge-$(VERSION)
APP := $(if $(wildcard appinfo/info.xml),.,ftpbridge)
APP_PARTS := appinfo lib templates js css l10n
.PHONY: test release

test:
	sh -n deploy/openrc/ftpbridge
	find $(APP)/lib $(APP)/templates -name '*.php' -exec php -l {} \; | awk '{print} !/^No syntax errors/ {failed=1} END {exit failed}'
	cd gateway && go vet ./... && go test -race ./...

release:
	mkdir -p dist
	@set -eu; \
	stage=$$(mktemp -d dist/release.XXXXXXXX); \
	dest=$$stage/$(NAME); \
	mkdir -p "$$dest/bin" "$$dest/ftpbridge" "$$dest/gateway"; \
	cp -R $(addprefix $(APP)/,$(APP_PARTS)) COPYING "$$dest/ftpbridge/"; \
	cp -R licenses deploy tests Makefile COPYING README.md "$$dest/"; \
	cp gateway/*.go gateway/go.mod gateway/go.sum "$$dest/gateway/"; \
	for arch in amd64 arm64; do \
		(cd gateway && GOOS=linux GOARCH=$$arch CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o "../$$dest/bin/ftpbridge-linux-$$arch" .); \
	done; \
	chmod -R u+rwX,go+rX "$$dest"; \
	tar -C "$$stage" -czf dist/$(NAME).tar.gz $(NAME); \
	rm -r "$$stage"; \
	cd dist && sha256sum $(NAME).tar.gz > $(NAME).tar.gz.sha256
