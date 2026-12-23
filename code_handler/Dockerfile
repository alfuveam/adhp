FROM golang:1.27-alpine as builder

WORKDIR /app

COPY ./handler/go.mod ./handler/go.sum ./

RUN go mod download && go mod verify

COPY . .

RUN go build -o /bin/code_handler ./handler/code_handler.go

# para usar o apk
FROM alpine:3.25

WORKDIR /app

COPY --from=builder /usr/local/go /usr/local/go
COPY --from=builder /bin/code_handler .

RUN apk add --no-cache python3 py3-pytest
ENV PATH=$PATH:/usr/local/go/bin

# O código do aluno roda com este usuário: sem root e só com /app/codes e /tmp graváveis.
RUN mkdir -p /app/codes && chown 65532:65532 /app/codes
USER 65532:65532

EXPOSE 8302

ENTRYPOINT ["./code_handler"]
