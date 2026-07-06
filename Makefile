.PHONY: build build-linux test docker docker-push deploy deploy-ack tidy lint run-local e2e-test test-feishu

IMAGE ?= crpi-o08cwsvzvszpfel7.cn-chengdu.personal.cr.aliyuncs.com/kube-ai-diagnoser/diagnoser:v1.0.7

build:
	go build -o bin/diagnoser ./cmd/diagnoser

build-linux:
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -ldflags="-s -w" -o bin/diagnoser ./cmd/diagnoser

test:
	go test ./...

tidy:
	go mod tidy

docker: build-linux
	docker build -t $(IMAGE) .

docker-push: docker
	docker push $(IMAGE)

deploy:
	kubectl apply -f deploy/rbac.yaml
	kubectl apply -f deploy/configmap.yaml
	kubectl apply -f deploy/secret.yaml
	kubectl apply -f deploy/deployment.yaml

deploy-ack:
	./scripts/deploy-ack.sh $(or $(TAG),v1.0.7)

lint:
	go vet ./...

run-local:
	AI_API_KEY=$${AI_API_KEY} FEISHU_WEBHOOK_URL=$${FEISHU_WEBHOOK_URL} \
	go run ./cmd/diagnoser -config config.example.yaml

e2e-test:
	./scripts/e2e-test.sh

test-feishu:
	./scripts/test-feishu.sh
