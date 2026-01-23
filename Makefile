BINARY_NAME=ds18b20-exporter
VERSION?=1.0.0
GO=go

.PHONY: build
build:
	$(GO) build -o $(BINARY_NAME) .

.PHONY: build-arm
build-arm:
	GOOS=linux GOARCH=arm GOARM=7 $(GO) build -o $(BINARY_NAME) .

.PHONY: test
test:
	$(GO) test -v ./...

.PHONY: clean
clean:
	rm -f $(BINARY_NAME)
	$(GO) clean

.PHONY: run
run: build
	./$(BINARY_NAME) --log debug

.PHONY: deps
deps:
	$(GO) mod download
	$(GO) mod tidy

.PHONY: install
install: build-arm
	sudo cp $(BINARY_NAME) /usr/local/bin/
	sudo chmod +x /usr/local/bin/$(BINARY_NAME)
	sudo useradd -r -s /bin/false prometheus || true
	sudo mkdir -p /opt/ds18b20-exporter
	sudo chown prometheus:prometheus /opt/ds18b20-exporter

.PHONY: service-install
service-install: install
	sudo cp systemd/$(BINARY_NAME).service /etc/systemd/system/
	sudo systemctl daemon-reload
	sudo systemctl enable $(BINARY_NAME)

.PHONY: service-start
service-start:
	sudo systemctl start $(BINARY_NAME)

.PHONY: service-stop
service-stop:
	sudo systemctl stop $(BINARY_NAME)

.PHONY: service-status
service-status:
	sudo systemctl status $(BINARY_NAME)

.PHONY: logs
logs:
	sudo journalctl -u $(BINARY_NAME) -f
