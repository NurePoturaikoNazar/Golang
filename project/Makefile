.PHONY: build build-gocv test race bench bench-trackers
build:
	go build -o lookout ./cmd/lookout
build-gocv:
	go build -tags gocv -o lookout ./cmd/lookout
test:
	go test ./...
race:
	go test -race ./...
bench:
	go run ./cmd/lookout bench
bench-trackers:
	go run ./cmd/lookout bench --eval
