# The box packages are installed in: Node, curl (which install scripts, and
# attackers, commonly use) and the compiler tools native packages build with.
# The box is offline, so node-gyp is pointed at the headers already in the image
# instead of downloading them.
FROM node:22-slim
RUN apt-get update && apt-get install -y --no-install-recommends curl ca-certificates python3 make g++ && rm -rf /var/lib/apt/lists/*
ENV npm_config_nodedir=/usr/local
