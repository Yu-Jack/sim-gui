.DEFAULT_GOAL := build

.PHONY: build verify start tags

build:
	./scripts/build

verify:
	./scripts/verify.sh

start:
	./scripts/start

tags:
	gotags -R pkg > TAGS
