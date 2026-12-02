.PHONY: check dev down logs start start-miner screen-preview screen-build screen-test screen-preview-go deploy

check:
	npm run check

dev:
	npm run dev

start:
	docker compose up -d --build

start-miner:
	docker compose --profile miner up -d --build

down:
	docker compose --profile miner down

logs:
	docker compose --profile miner logs -f --tail=200

# Python agent (legacy, still installed on the reference box until the Go
# agent is switched over).
screen-preview:
	python3 hardware/screen-agent/screen_agent.py --once --fixture hardware/screen-agent/fixture.json --output hardware/screen-agent/preview.png

# Go agent: same config file, same /api/screen payload, ~5 MB RSS instead of
# ~18 MB and no numpy/PIL dependency.
screen-build:
	cd hardware/screen-agent-go && GOOS=linux GOARCH=arm64 CGO_ENABLED=0 go build -trimpath -ldflags="-s -w" -o nodi-screen .

screen-test:
	cd hardware/screen-agent-go && go test ./...

screen-preview-go:
	cd hardware/screen-agent-go && go run . --once --fixture ../../hardware/screen-agent/fixture.json --output ../../hardware/screen-agent/preview-go.png

deploy:
	./deploy.sh
