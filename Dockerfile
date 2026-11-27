FROM golang:alpine AS golang
WORKDIR /backend
COPY ./backend .
RUN go build


FROM node:24.22.3-alpine AS node
WORKDIR /frontend
COPY ./soybean-admin .
RUN rm -rf node_modules
RUN npm install -g pnpm@9.15.9
ARG VITE_SOURCE_URL
RUN pnpm install --frozen-lockfile && VITE_SOURCE_URL="$VITE_SOURCE_URL" pnpm build

FROM alpine:3.20.3
ENV ADMIN_USER=
ENV ADMIN_PASS=
WORKDIR /app
COPY ./docker/start.sh .
COPY LICENSE ./LICENSE
COPY soybean-admin/LICENSE ./LICENSE-soybean-admin
COPY --from=golang /backend/rustdesk-api-server-pro .
COPY --from=golang /backend/server.yaml .
COPY --from=node /frontend/dist ./dist
RUN apk add tzdata
EXPOSE 8080
CMD [ "sh", "/app/start.sh"]
