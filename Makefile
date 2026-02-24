.PHONY: build test install clean

build:
	go build -o bin/irx ./cmd/irx/

test:
	go test ./...

install:
	go install ./cmd/irx/

clean:
	rm -rf bin/
