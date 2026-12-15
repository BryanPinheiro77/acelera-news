# Next.js standalone server. API_ORIGIN and SITE_URL are runtime settings.
FROM node:24-alpine AS deps
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci --no-fund --no-audit

FROM node:24-alpine AS build
WORKDIR /app
# The commit SHA of this release; open tabs compare it with the server (ADR 0046).
ARG RELEASE=""
ENV NEXT_TELEMETRY_DISABLED=1 NEXT_PUBLIC_RELEASE=$RELEASE
COPY --from=deps /app/node_modules ./node_modules
COPY . .
RUN npm run build

FROM node:24-alpine
WORKDIR /app
ARG RELEASE=""
ENV NODE_ENV=production NEXT_TELEMETRY_DISABLED=1 HOSTNAME=0.0.0.0 PORT=3000 ACELERA_RELEASE=$RELEASE
COPY --from=build --chown=node:node /app/.next/standalone ./
COPY --from=build --chown=node:node /app/.next/static ./.next/static
COPY --from=build --chown=node:node /app/public ./public
USER node
EXPOSE 3000
CMD ["node", "server.js"]
