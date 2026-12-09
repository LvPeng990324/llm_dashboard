.PHONY: all build clean

all:
	cd web && npm run build
	go build -o llmrelay .

build: all

clean:
	rm -f llmrelay llmrelay.exe llmrelay.db llmrelay.db-shm llmrelay.db-wal
	rm -rf web/dist web/node_modules
