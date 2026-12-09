.DEFAULT_GOAL := build

IMAGE_PLATFORM ?= linux/amd64
REGISTRY ?=
TAG ?= dev
PUSH ?= false
IMAGE_OUTPUT = $(if $(filter true,$(PUSH)),--push,--load)
IMAGE_PREFIX = $(if $(REGISTRY),$(patsubst %/,%,$(REGISTRY))/)
SERVER_IMAGE ?= $(IMAGE_PREFIX)sim-gui:$(TAG)
SIMULATOR_IMAGE ?= $(IMAGE_PREFIX)sim-gui-simulator:$(TAG)
AI_AGENT_IMAGE ?= $(IMAGE_PREFIX)sim-gui-pi:$(TAG)

.PHONY: build verify start tags docker-build docker-build-server docker-build-simulator docker-build-ai-agent

build:
	./scripts/build

verify:
	./scripts/verify.sh

start:
	./scripts/start

tags:
	gotags -R pkg > TAGS

docker-build: docker-build-server docker-build-simulator docker-build-ai-agent
	@printf '\n%s:\n  %s\n  %s\n  %s\n' \
		"$(if $(filter true,$(PUSH)),Pushed images,Loaded images)" \
		"$(SERVER_IMAGE)" "$(SIMULATOR_IMAGE)" "$(AI_AGENT_IMAGE)"

docker-build-server:
	docker buildx build --platform "$(IMAGE_PLATFORM)" $(IMAGE_OUTPUT) -t "$(SERVER_IMAGE)" -f Dockerfile .

docker-build-simulator:
	docker buildx build --platform "$(IMAGE_PLATFORM)" $(IMAGE_OUTPUT) -t "$(SIMULATOR_IMAGE)" -f Dockerfile.simulator .

docker-build-ai-agent:
	docker buildx build --platform "$(IMAGE_PLATFORM)" $(IMAGE_OUTPUT) -t "$(AI_AGENT_IMAGE)" -f pi-agent/Dockerfile pi-agent
