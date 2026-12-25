start:
	./cmd/centrifugo-proxy.exe  serve

build:
	go build -o ./cmd/centrifugo-proxy.exe ./cmd/centrifugo-proxy

serve:
	go run ./cmd/centrifugo-proxy/main.go serve