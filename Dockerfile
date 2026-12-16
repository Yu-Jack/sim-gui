FROM --platform=$BUILDPLATFORM node:22-bookworm AS frontend
WORKDIR /app/ui
COPY ui/package.json ui/yarn.lock ./
RUN yarn install --frozen-lockfile
COPY ui/ ./
RUN yarn build

FROM --platform=$BUILDPLATFORM golang:1.26.11-bookworm AS backend
ARG TARGETARCH
WORKDIR /app
COPY go.mod go.sum ./
RUN go mod download
COPY main.go ./
COPY pkg/ ./pkg/
COPY --from=frontend /app/ui/dist/ ./pkg/server/static/
RUN CGO_ENABLED=0 GOOS=linux GOARCH=${TARGETARCH} go build -trimpath -o /out/sim-cli .

FROM debian:bookworm-slim
ARG TARGETARCH
ARG KUBECTL_VERSION=v1.33.9
RUN apt-get update && apt-get install -y --no-install-recommends ca-certificates curl xz-utils \
    && curl -fsSLo /usr/local/bin/kubectl "https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/${TARGETARCH}/kubectl" \
    && curl -fsSLo /tmp/kubectl.sha256 "https://dl.k8s.io/release/${KUBECTL_VERSION}/bin/linux/${TARGETARCH}/kubectl.sha256" \
    && echo "$(cat /tmp/kubectl.sha256)  /usr/local/bin/kubectl" | sha256sum -c - \
    && chmod 0755 /usr/local/bin/kubectl \
    && rm /tmp/kubectl.sha256 \
    && rm -rf /var/lib/apt/lists/* \
    && mkdir -p /data /home/sim-gui \
    && chown 1000:1000 /data /home/sim-gui
COPY --from=backend /out/sim-cli /usr/local/bin/sim-cli
ENV HOME=/home/sim-gui
USER 1000:1000
ENTRYPOINT ["/usr/local/bin/sim-cli"]
CMD ["server", "--addr=0.0.0.0:8080", "--data-dir=/data", "--runtime=kubernetes"]
