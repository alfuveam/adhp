ARG NODE_VERSION=26

FROM node:${NODE_VERSION}-slim as base

ARG PORT=5190

# ENV NODE_ENV=production

WORKDIR /app

# Build
FROM base as build

COPY --link package.json package-lock.json .
RUN npm install --production=false

COPY --link . .

RUN npm run build
RUN npm prune

# Run
FROM base

ENV PORT=$PORT

COPY --from=build --chown=node:node /app/.output /app/.output
# Optional, only needed if you rely on unbundled dependencies
# COPY --from=build /app/node_modules /app/node_modules

USER node

CMD [ "node", ".output/server/index.mjs" ]