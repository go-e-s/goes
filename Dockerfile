FROM scratch
WORKDIR /app
COPY container.stage goes
ENTRYPOINT ["/app/goes"]
