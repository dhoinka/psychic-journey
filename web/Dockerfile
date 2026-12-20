FROM --platform=$BUILDPLATFORM node:26-alpine AS build
WORKDIR /app
COPY package*.json ./
RUN npm ci
COPY . .
RUN npm run build

FROM caddy:2-alpine
LABEL org.opencontainers.image.source="https://github.com/dhoinka/psychic-journey"
COPY Caddyfile /etc/caddy/Caddyfile
COPY --from=build /app/dist/client /srv
