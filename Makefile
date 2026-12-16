# The image is built for TrueNAS SCALE (spec 41).
IMAGE    ?= onkisdocker/venue-remote-control
PLATFORM ?= linux/amd64
TAG      ?= $(shell git rev-parse --short HEAD)

BUILDX = docker buildx build --platform $(PLATFORM) -t $(IMAGE):$(TAG) -t $(IMAGE):latest

.DEFAULT_GOAL := help
.PHONY: help build test image image-demo push

help: ## List the targets
	@awk -F ':.*## ' '/^[a-z-]+:.*## /{printf "  make %-11s %s\n", $$1, $$2}' $(MAKEFILE_LIST)

build: ## Build bin/venue for this computer
	go build -o bin/venue ./cmd/venue

test: ## Run the tests
	go test ./...

image: ## Build the image and keep it in the local Docker
	$(BUILDX) --load .

image-demo: ## Run the local image as a pretend console on http://localhost:8080
	docker run --rm --platform $(PLATFORM) -p 8080:8080 $(IMAGE):latest serve --demo

push: ## Build the image and push it to Docker Hub (commit first; needs docker login)
	@if [ -n "$$(git status --porcelain)" ]; then \
		echo "There are uncommitted changes. Commit them first, so that tag $(TAG) names what is in the image."; \
		exit 1; \
	fi
	$(BUILDX) --push .
	@echo "Pushed $(IMAGE):$(TAG) and $(IMAGE):latest"
