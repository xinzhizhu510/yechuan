FROM --platform=$BUILDPLATFORM node:24.19.0-bookworm-slim AS web
WORKDIR /build
COPY package.json package-lock.json ./
RUN npm ci --no-audit --no-fund
COPY tsconfig.json vite.config.ts ./
COPY apps/web/ apps/web/
RUN npm run build

FROM --platform=$BUILDPLATFORM golang:1.25.7-alpine3.23 AS api
WORKDIR /build
COPY apps/api/go.mod apps/api/go.sum ./
RUN go mod download && go mod verify
COPY apps/api/ ./
ARG TARGETOS TARGETARCH
RUN --mount=type=cache,target=/root/.cache/go-build \
    CGO_ENABLED=0 GOOS=$TARGETOS GOARCH=$TARGETARCH go build -mod=readonly -trimpath -o /yechuan ./cmd/yechuan

FROM alpine:3.23.3
WORKDIR /app
ARG REVISION=local
LABEL org.opencontainers.image.title="YeChuan" org.opencontainers.image.revision=$REVISION
COPY --from=api /yechuan /app/yechuan
COPY --from=web /build/dist/ /app/dist/
COPY LICENSE THIRD_PARTY_NOTICES.txt /app/licenses/
USER 10001:10001
ENV HOST=0.0.0.0 PORT=4180
EXPOSE 4180
HEALTHCHECK --interval=10s --timeout=3s --start-period=3s --retries=3 CMD wget -q -O /dev/null http://127.0.0.1:4180/readyz || exit 1
ENTRYPOINT ["/app/yechuan"]
