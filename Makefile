# Development tasks; "make help" lists them.
VERSION := $(shell cat VERSION)
SCRIPTS := install.sh setup.sh guard/guard.sh test/e2e.sh test/install.sh test/npm.sh ios/build-go.sh scripts/package.sh

.PHONY: help lint test e2e cli app screenshots ios package-cli package-npm package-macos package-windows package-linux package-android clean

help: ## Show this list
	@awk -F ':.*## ' '/^[a-z0-9-]+:.*## / {printf "  %-18s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

lint: ## Check formatting and find mistakes (needs shellcheck and actionlint)
	@test -z "$$(gofmt -l .)" || { echo "run gofmt -w on:"; gofmt -l .; exit 1; }
	go vet ./...
	go tool staticcheck ./...
	go mod tidy -diff
	shellcheck $(SCRIPTS)
	actionlint

test: ## Unit tests
	go test -race ./...

e2e: ## Tests with real containers (needs Docker)
	./test/e2e.sh
	./test/install.sh

cli: ## Build the command line app into dist/
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o dist/tunnelvision ./cmd/tunnelvision

app: ## Run the graphical app
	go run ./cmd/tunnelvision-app

screenshots: ## Render the app screens for the documentation
	go test ./internal/gui -run TestScenes -count=1 -screenshots "$(CURDIR)/docs/images/screens"

ios/Assets.xcassets/AppIcon.appiconset: cmd/tunnelvision-app/appicon.png
	mkdir -p $@
	cp $< $@/icon.png
	echo '{"images":[{"idiom":"universal","platform":"ios","size":"1024x1024","filename":"icon.png"}],"info":{"version":1,"author":"xcode"}}' > $@/Contents.json

ios: ios/Assets.xcassets/AppIcon.appiconset ## Generate the Xcode project (needs XcodeGen; DEVELOPMENT_TEAM=<id> to sign)
	cd ios && VERSION=$(VERSION) DEVELOPMENT_TEAM=$(DEVELOPMENT_TEAM) xcodegen generate

package-cli package-npm package-macos package-windows package-linux package-android: package-%: ## Build release files into dist/
	./scripts/package.sh $*

clean: ## Remove build results
	rm -rf dist ios/Tunnelvision.xcodeproj ios/Info.plist ios/Assets.xcassets
