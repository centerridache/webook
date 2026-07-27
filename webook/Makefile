.PHONY: docker
docker:
	@rm webook || true
	@$env:GOOS="linux"; $env:GOARCH="arm"; go build -tag=k8s -o webook .
	@docker rmi -f webook/webook:v0.0.1
	@docker build -t webook/webook:v0.0.1 .
