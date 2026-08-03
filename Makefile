# terraform-provider-kuvasz
#
# `make install` puts the provider into Terraform's local filesystem mirror so
# that a configuration can require socialtechnologylab/kuvasz without the
# registry being involved.

BINARY  := terraform-provider-kuvasz
VERSION ?= 0.1.0
HOSTNAME := registry.terraform.io
NAMESPACE := socialtechnologylab
NAME := kuvasz
OS_ARCH := $(shell go env GOOS)_$(shell go env GOARCH)
MIRROR := $(HOME)/.terraform.d/plugins/$(HOSTNAME)/$(NAMESPACE)/$(NAME)/$(VERSION)/$(OS_ARCH)

TFPLUGINDOCS := github.com/hashicorp/terraform-plugin-docs/cmd/tfplugindocs@v0.23.0

.PHONY: default build test testacc install docs fmt vet lint clean

default: build

## build: compile the provider binary into the working directory
build:
	go build -ldflags "-X main.version=$(VERSION)" -o $(BINARY)

## test: unit tests only (no network, no Terraform)
test:
	go test ./... $(TESTARGS) -timeout=120s

## testacc: acceptance tests against a real Kuvasz instance.
## Requires KUVASZ_ENDPOINT and KUVASZ_API_KEY. Creates and destroys resources
## named tfacc-*.
testacc:
	TF_ACC=1 go test ./internal/provider/... -v $(TESTARGS) -timeout=30m

## install: build and copy into the local Terraform plugin mirror
install: build
	mkdir -p $(MIRROR)
	cp $(BINARY) $(MIRROR)/$(BINARY)_v$(VERSION)

## docs: regenerate docs/ from the provider schema and examples/
## Run this after changing any schema description.
docs:
	go run $(TFPLUGINDOCS) generate --provider-name $(NAME)

fmt:
	gofmt -s -w .

vet:
	go vet ./...

lint: fmt vet

clean:
	rm -f $(BINARY)
