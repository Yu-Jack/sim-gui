.DEFAULT_GOAL := build

IMAGE_PLATFORM ?= linux/amd64
REGISTRY ?=
IMAGE_PREFIX = $(if $(REGISTRY),$(patsubst %/,%,$(REGISTRY))/)
SERVER_IMAGE ?= $(IMAGE_PREFIX)sim-gui:dev
SIMULATOR_IMAGE ?= $(IMAGE_PREFIX)sim-gui-simulator:dev

.PHONY: build verify start tags docker-build docker-build-server docker-build-simulator

build:
	./scripts/build

verify:
	./scripts/verify.sh

start:
	./scripts/start

tags:
	gotags -R pkg > TAGS

docker-build: docker-build-server docker-build-simulator

docker-build-server:
	docker buildx build --platform "$(IMAGE_PLATFORM)" --load -t "$(SERVER_IMAGE)" -f Dockerfile .

docker-build-simulator:
	docker buildx build --platform "$(IMAGE_PLATFORM)" --load -t "$(SIMULATOR_IMAGE)" -f Dockerfile.simulator .
