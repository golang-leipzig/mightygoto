BIN := bin

.PHONY: all build test vet fmt run clean
all: build

build:
	mkdir -p $(BIN)
	go build -o $(BIN)/mtyd ./cmd/mtyd
	go build -o $(BIN)/mty ./cmd/mty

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
