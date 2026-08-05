.PHONY: build run test clean

build:
	go build -o bin/iacp-gateway .

run:
	go run main.go --port 8080

test:
	go test ./...

clean:
	rm -rf bin/
