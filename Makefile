RESET = \033[0m
YELLOW = \033[0;33m

NAME ?= ""
PORT ?= 8080

.SILENT:

install:
	echo -e "Installing..."
	@curl -sSfL https://golangci-lint.run/install.sh | sh -s -- -b $$(go env GOPATH)/bin v2.13.0
	echo -e "Installing done !"

run-server:
	go run server/* 4242

run-client:
	@if [ -z "$(NAME)" ]; then \
		echo -e "$(YELLOW)Command -> make run-client NAME=<login>$(RESET)"; \
	else \
		go run main.go -port 4242 -name "$(NAME)"; \
	fi

run-client-gui:
	echo "Open -> http://localhost:$(PORT)"
	cd gui/ && go run . --port=$(PORT)

lint: 
	$(HOME)/go/bin/golangci-lint run

clean:
	rm -rf $(HOME)/go/bin/golangci-lint

help:
	echo
	echo -e "Install           ->   make install"
	echo -e "Lint              ->   make lint"
	echo -e "Clean             ->   make clean"
	echo -e "Run-server        ->   make run-server"
	echo -e "Run-client        ->   make run-client NAME=$(YELLOW)<login>$(RESET)"
	echo -e "Run-client-gui    ->   make run-client-gui PORT=$(YELLOW)<port>$(RESET)"
	echo

.PHONY: install run-server run-client run-client-gui lint clean
