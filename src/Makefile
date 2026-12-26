# PLATFORMS := darwin/amd64 darwin/arm64 freebsd/amd64 linux/386 linux/amd64 linux/arm linux/arm64 linux/mipsle windows/386 windows/amd64 windows/arm windows/arm64
PLATFORMS := linux/amd64 linux/386 linux/arm linux/arm64 linux/mipsle linux/riscv64 windows/amd64 freebsd/amd64 darwin/amd64 darwin/arm64
# Version to build into the binary. Releases use their tag: make binary VERSION=1.2.3
VERSION = dev
VERSION_FLAG = -X main.SYSTEM_VERSION=$(VERSION)
temp = $(subst /, ,$@)
os = $(word 1, $(temp))
arch = $(word 2, $(temp))

#all:  web.tar.gz $(PLATFORMS) fixwindows connector_file_checksum.sha1
all:  clear_old web $(PLATFORMS) fixwindows

binary: $(PLATFORMS)

# Print the platforms as a JSON list. The release workflow runs one build job for each.
platforms:
	@printf '%s\n' $(PLATFORMS) | jq -Rnc '[inputs]'

# Build the admin panel, then Connector for this computer with the panel embedded into the binary
build: web
	go build -ldflags "$(VERSION_FLAG)" -o connector

# Build the admin panel (web/app) into web/dist. Requires Bun.
# go build embeds that folder. Without this step, the binary has no admin panel.
web:
	cd web && bun install --frozen-lockfile && bun run build

.PHONY: build web platforms

hash: connector_file_checksum.sha1

clean: 
	rm -f connector_*_*
	rm -f web.tar.gz

$(PLATFORMS):
	@echo "Building $(os)/$(arch)"
	GOROOT_FINAL=Git/ GOOS=$(os) GOARCH=$(arch) $(if $(filter linux/arm,$(os)/$(arch)),GOARM=6,) CGO_ENABLED="0" go build -o './dist/connector_$(os)_$(arch)'  -ldflags "-s -w $(VERSION_FLAG)" -trimpath
#	GOROOT_FINAL=Git/ GOOS=$(os) GOARCH=$(arch) GOARM=6 go build -o './dist/connector_$(os)_$(arch)'  -ldflags "-s -w" -trimpath


fixwindows:
	-mv ./dist/connector_windows_amd64 ./dist/connector_windows_amd64.exe
#	-mv ./dist/connector_windows_arm64 ./dist/connector_windows_arm64.exe


clear_old:
	-rm -rf ./dist/
	-mkdir ./dist/

web.tar.gz:
	
	@echo "Removing old build resources, if exists"
	-rm -rf ./dist/
	-mkdir ./dist/

	@echo "Moving subfolders to build folder"
	-cp -r ./web/dist ./dist/web/
	-cp -r ./system ./dist/system/

	@ echo "Remove sensitive information"
	-rm -rf ./dist/certs/
	-rm -rf ./dist/conf/
	-rm -rf ./dist/rules/


	@echo "Creating tarball for all required files"
	-rm ./dist/web.tar.gz
	-cd ./dist/ && tar -czf ./web.tar.gz system/ web/

	@echo "Clearing up unzipped folder structures"
	-rm -rf "./dist/web"
	-rm -rf "./dist/system"

connector_file_checksum.sha1:
	@echo "Generating the checksum, if sha1sum installed"
	-sha1sum ./dist/web.tar.gz > ./dist/connector_file_checksum.sha1