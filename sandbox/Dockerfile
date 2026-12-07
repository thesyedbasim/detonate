# The box packages are installed in: Node, plus curl, which install scripts
# (and attackers) commonly use.
FROM node:22-slim
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates && rm -rf /var/lib/apt/lists/*
