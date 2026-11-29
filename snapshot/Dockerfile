FROM public.ecr.aws/ubuntu/ubuntu:24.04 AS builder

RUN apt-get update && apt-get install -y \
    wget ca-certificates make \
    && rm -rf /var/lib/apt/lists/*

COPY go.mod /tmp/go.mod
RUN GO_VERSION=$(awk '$1 == "go" {print $2}' /tmp/go.mod) && \
    wget -O /tmp/go.tar.gz "https://go.dev/dl/go${GO_VERSION}.linux-amd64.tar.gz" && \
    tar -C /usr/local -xzf /tmp/go.tar.gz && \
    rm /tmp/go.tar.gz

ENV PATH="/usr/local/go/bin:${PATH}"

WORKDIR /build

COPY . .

RUN make snapshot_build

FROM public.ecr.aws/ubuntu/ubuntu:24.04

RUN apt-get update && apt-get install -y \
    ca-certificates tzdata unattended-upgrades \
    && rm -rf /var/lib/apt/lists/*

WORKDIR /app

COPY --from=builder /build/target/YourPlaceSnapshot .

VOLUME ["/root/YourPlaceSnapshot"]

CMD ["./YourPlaceSnapshot", "-d"]
