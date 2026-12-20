.PHONY: dev-backend dev-frontend build-frontend test build-check image deploy

# Machine-specific settings (DEPLOY_HOST, DEPLOY_DIR) can live in local.mk,
# which is not tracked. Example:
#   DEPLOY_HOST := user@my-server
-include local.mk

# Run the Go server locally against ./tmp/data on port 8080.
# APP_PASSWORD and SESSION_SECRET come from the environment, with dev-only
# defaults. They are read by the shell, not by make, so a bcrypt hash
# (which is full of "$") passes through unchanged.
dev-backend:
	@mkdir -p tmp/data
	PORT=8080 DATA_DIR=./tmp/data COOKIE_SECURE=false \
	APP_PASSWORD="$${APP_PASSWORD:-dev}" \
	SESSION_SECRET="$${SESSION_SECRET:-dev-only-session-secret-0123456789abcdef}" \
	go run ./cmd/server

# Frontend dependencies are installed from the lockfile, and only when
# package.json or the lockfile is newer than the last install.
NPM_STAMP := frontend/node_modules/.package-lock.json

$(NPM_STAMP): frontend/package.json frontend/package-lock.json
	cd frontend && npm ci --no-audit --no-fund
	@touch $@

# Vite dev server on http://localhost:5173 with hot reload. /api is proxied
# to the Go server on :8080, so run `make dev-backend` in another terminal.
dev-frontend: $(NPM_STAMP)
	cd frontend && npm run dev

# Typecheck and build the frontend into frontend/dist, which the Go binary
# embeds. Any `go build` or `go run` after this serves the new UI.
build-frontend: $(NPM_STAMP)
	cd frontend && npm run build

# Go tests and the frontend typecheck. The Go tests do not need a frontend
# build: without one, only the dist/.gitkeep placeholder is embedded.
test: $(NPM_STAMP)
	CGO_ENABLED=0 go test ./...
	cd frontend && npm run typecheck

# Build the frontend, then verify the server (with the UI embedded)
# cross-compiles without cgo for both image platforms. No binary is written.
build-check: build-frontend
	CGO_ENABLED=0 GOOS=linux GOARCH=amd64 go build -o /dev/null ./cmd/server
	CGO_ENABLED=0 GOOS=linux GOARCH=arm64 go build -o /dev/null ./cmd/server
	@echo "linux/amd64 and linux/arm64 builds OK (CGO_ENABLED=0, frontend embedded)"

# ---- Docker image and deploy --------------------------------------------------

# docker-compose.yml runs this name; change both together.
IMAGE ?= cave:latest
# Platform of the image: empty for this machine's own, or e.g. linux/arm64.
PLATFORM ?=

# Build the image into the local Docker image store. The build stages run on
# this machine's architecture and Go cross-compiles, so building for another
# platform needs no emulation. Attestations are off so the result is one plain
# image, which `docker save` exports as-is. $(call build_image,<platform>)
build_image = docker buildx build $(if $(1),--platform $(1)) --provenance=false --sbom=false --tag $(IMAGE) --load .

image:
	$(call build_image,$(PLATFORM))
	@echo "$(IMAGE) built for $$(docker image inspect --format '{{.Os}}/{{.Architecture}}' $(IMAGE))"

# The server, as ssh reaches it (user@host), and the directory there that
# holds docker-compose.yml, .env and data/ (relative paths start at the home
# directory). Set them in local.mk or on the command line.
DEPLOY_HOST ?=
DEPLOY_DIR ?= cave

# Build the image for the server's architecture, send it through ssh (no
# registry), and restart the container with it. The server needs Docker with
# the compose plugin, rsync, and a $(DEPLOY_DIR)/.env, which this target never
# reads or changes.
deploy:
	@test -n "$(DEPLOY_HOST)" \
		|| { echo "Set DEPLOY_HOST (user@host), in local.mk or as: make deploy DEPLOY_HOST=user@host" >&2; exit 1; }
	@ssh $(DEPLOY_HOST) 'test -f $(DEPLOY_DIR)/.env' \
		|| { echo "$(DEPLOY_HOST):$(DEPLOY_DIR)/.env is missing. Create it from .env.example first." >&2; exit 1; }
	@arch=$$(ssh $(DEPLOY_HOST) "docker version --format '{{.Server.Arch}}'") && test -n "$$arch" \
		|| { echo "Docker does not answer on $(DEPLOY_HOST) (is the user in the docker group?)" >&2; exit 1; }; \
		echo "Building $(IMAGE) for linux/$$arch"; \
		$(call build_image,linux/$$arch)
	ssh $(DEPLOY_HOST) 'mkdir -p $(DEPLOY_DIR)/data'
	rsync docker-compose.yml $(DEPLOY_HOST):$(DEPLOY_DIR)/docker-compose.yml
	old=$$(ssh $(DEPLOY_HOST) "docker image inspect --format '{{.Id}}' $(IMAGE)" 2>/dev/null); \
	docker save $(IMAGE) | gzip | ssh $(DEPLOY_HOST) 'gunzip | docker load' \
	&& ssh $(DEPLOY_HOST) 'cd $(DEPLOY_DIR) && docker compose up -d' \
	&& new=$$(ssh $(DEPLOY_HOST) "docker image inspect --format '{{.Id}}' $(IMAGE)") \
	&& if [ -n "$$old" ] && [ "$$old" != "$$new" ]; then \
		ssh $(DEPLOY_HOST) "docker image rm $$old" || echo "Could not remove the previous $(IMAGE) ($$old)" >&2; \
	fi
	@echo "Deployed $(IMAGE) to $(DEPLOY_HOST):$(DEPLOY_DIR)"
