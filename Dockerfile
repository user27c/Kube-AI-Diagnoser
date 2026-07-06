FROM alpine:3.19

RUN apk add --no-cache ca-certificates tzdata

COPY bin/diagnoser /diagnoser

EXPOSE 8080
USER nobody
ENTRYPOINT ["/diagnoser"]
