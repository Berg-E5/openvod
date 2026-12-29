.PHONY: admin next test vet build clean

admin:
	cd apps/admin && npm ci && npm run build

next:
	cd apps/web-next && npm ci && npm run build

test:
	go test -v -count=1 ./...

vet:
	go vet ./...

build: admin vet
	mkdir -p bin
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/openvod-server ./cmd/server
	CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o bin/openvod-transcoder ./cmd/transcoder

clean:
	rm -rf bin/ data/transcode_tmp/
