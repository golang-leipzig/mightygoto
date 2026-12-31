BIN := bin

.PHONY: all build test vet fmt run clean
all: build

build:
	mkdir -p $(BIN)
	go build -o $(BIN)/mtyd ./cmd/mtyd
	go build -o $(BIN)/mty ./cmd/mty
	go build -o $(BIN)/mty-seed2026 ./demo/seed2026

test:
	go test ./...

vet:
	go vet ./...

fmt:
	gofmt -l . | grep . && exit 1 || true
	go mod tidy

run: build
	$(BIN)/mtyd --addr 127.0.0.1:8080 --data data --out out

clean:
	rm -rf $(BIN) data out

demo: build
	@mkdir -p demo
	vhs demo/mightygoto.tape
	vhs demo/year-2026.tape
