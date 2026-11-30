FROM golang:1.27.3-alpine AS builder
WORKDIR /workspace
COPY go.mod go.sum ./
RUN go mod download
COPY cmd ./cmd
COPY internal ./internal
COPY migrations ./migrations
RUN CGO_ENABLED=0 go build -mod=readonly -trimpath -o /out/cardwise ./cmd/cardwise
# A named volume inherits the non-root directory's ownership on first mount.
RUN mkdir -p /out/keys && touch /out/keys/.volume && chown -R 65532:65532 /out/keys && chmod 0700 /out/keys

FROM gcr.io/distroless/static-debian12:nonroot
COPY --from=builder /out/cardwise /cardwise
COPY --from=builder --chown=65532:65532 /out/keys/ /run/keys/
EXPOSE 8080
USER 65532:65532
ENTRYPOINT ["/cardwise"]
CMD ["serve"]
