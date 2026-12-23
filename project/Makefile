.PHONY: build build-gocv test race lint bench bench-trackers
build:
	go build -o lookout ./cmd/lookout
build-gocv:
	go build -tags gocv -o lookout ./cmd/lookout
test:
	go test ./...
race:
	go test -race ./...
lint:
	go run github.com/golangci/golangci-lint/v2/cmd/golangci-lint@v2.16.0 run ./...
bench:
	go run ./cmd/lookout bench
bench-trackers:
	go run ./cmd/lookout bench --eval
