# syntax=docker/dockerfile:1

FROM node:24-alpine AS build
WORKDIR /app
COPY package.json package-lock.json ./
RUN npm ci
COPY . .
ARG PUBLIC_SITE_URL=https://arbah.tn
ARG PUBLIC_STOREFRONT_PREVIEW_ORIGIN=https://demo.arbah.tn
ARG PUBLIC_EARLY_ACCESS_EMAIL=
ARG PUBLIC_EARLY_ACCESS_URL=
ENV PUBLIC_SITE_URL=${PUBLIC_SITE_URL} \
    PUBLIC_STOREFRONT_PREVIEW_ORIGIN=${PUBLIC_STOREFRONT_PREVIEW_ORIGIN} \
    PUBLIC_EARLY_ACCESS_EMAIL=${PUBLIC_EARLY_ACCESS_EMAIL} \
    PUBLIC_EARLY_ACCESS_URL=${PUBLIC_EARLY_ACCESS_URL}
RUN npm run build

FROM nginxinc/nginx-unprivileged:1.27-alpine AS runtime
COPY --chown=101:101 nginx.conf /etc/nginx/conf.d/default.conf
COPY --from=build --chown=101:101 /app/dist /usr/share/nginx/html
USER 101
EXPOSE 8080
HEALTHCHECK --interval=15s --timeout=3s --retries=5 --start-period=5s \
  CMD wget -qO- http://127.0.0.1:8080/healthz >/dev/null || exit 1
