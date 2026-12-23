GOOS ?= linux
GOARCH ?= amd64
IMAGE ?= webook/webook:v0.0.1

.PHONY: build docker
build:
	CGO_ENABLED=0 GOOS=$(GOOS) GOARCH=$(GOARCH) go build -trimpath -ldflags="-s -w" -tags=k8s -o webook .

docker:
	docker build -f Dockerfile -t $(IMAGE) ..
