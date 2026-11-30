.PHONY: docker-build k8s-up k8s-down k8s-status k8s-logs test

docker-build:
	docker build -t mini-ecommerce/auth-service:local -f auth-service/Dockerfile .
	docker build -t mini-ecommerce/product-service:local -f product-service/Dockerfile .
	docker build -t mini-ecommerce/order-service:local -f order-service/Dockerfile .
	docker build -t mini-ecommerce/notification-service:local -f notification-service/Dockerfile .

k8s-up:
	kubectl apply -k k8s/

k8s-down:
	kubectl delete -k k8s/

k8s-status:
	kubectl -n mini-ecommerce get pods,svc,pvc

k8s-wait:
	kubectl -n mini-ecommerce wait --for=condition=ready pod --all --timeout=180s

test:
	cd pkg && go test -count=1 -race ./...
	cd auth-service && go test -count=1 -race ./...
	cd product-service && go test -count=1 -race ./...
	cd order-service && go test -count=1 -race ./...
	cd notification-service && go test -count=1 -race ./...
