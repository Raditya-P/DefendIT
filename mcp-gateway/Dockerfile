# The MCP servers DefendIT offers out of the box, behind one address.
# Every package is pinned by version and checksum: package-lock.json, requirements.txt and the digest below.
FROM ghcr.io/github/github-mcp-server:v2.4.2@sha256:ee8e77d5aef64020a222d95900fc91064259dfd683b71db315c79a618d8eec97 AS github

FROM node:24.17.0-slim

RUN apt-get update \
    && apt-get install -y --no-install-recommends ca-certificates python3-venv \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /opt/gateway
COPY package.json package-lock.json ./
RUN npm ci --omit=dev --ignore-scripts --no-fund && npm cache clean --force

COPY requirements.txt ./
RUN python3 -m venv /opt/mitre \
    && /opt/mitre/bin/pip install --no-cache-dir --require-hashes --only-binary :all: -r requirements.txt

# The server downloads its data at the first start and ends when its input does.
RUN mkdir /opt/mitre/data \
    && MITRE_DATA_DIR=/opt/mitre/data /opt/mitre/bin/mitre-mcp < /dev/null \
    && test "$(ls /opt/mitre/data/*.json | wc -l)" -ge 3 \
    && chmod -R a+rX /opt/mitre

COPY --from=github /server/github-mcp-server /usr/local/bin/
COPY configure.mjs start.sh ./

USER node
EXPOSE 8000
HEALTHCHECK --interval=30s --timeout=5s --start-period=30s --retries=3 \
    CMD ["node", "-e", "fetch('http://127.0.0.1:8000/healthz').then((r) => process.exit(r.ok ? 0 : 1), () => process.exit(1))"]
ENTRYPOINT ["sh", "/opt/gateway/start.sh"]
