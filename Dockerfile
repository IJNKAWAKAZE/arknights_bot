# 编译阶段：在镜像里编译，不需要事先在本机准备二进制
FROM golang:1.26 AS build
WORKDIR /src
# 国内服务器下载依赖慢时可以换代理：docker compose build --build-arg GOPROXY=https://goproxy.cn,direct
ARG GOPROXY=https://proxy.golang.org,direct
ENV GOPROXY=$GOPROXY
# 先只复制 go.mod / go.sum 下载依赖，代码改动后重新构建时这一步可以用缓存
COPY src/go.mod src/go.sum ./
RUN go mod download
COPY src/ ./
RUN CGO_ENABLED=0 go build -o /arknights_bot .

# 运行阶段：ffmpeg、中文字体，以及 Playwright 的浏览器需要的系统库
FROM debian:12
WORKDIR /root
ENV TZ="Asia/Shanghai"

RUN apt update && apt install ffmpeg\
          fonts-noto-*\
          ca-certificates\
          libglib2.0-0\
          libnss3\
          libnspr4\
          libatk1.0-0\
          libatk-bridge2.0-0\
          libcups2\
          libdrm2\
          libdbus-1-3\
          libxcb1\
          libxkbcommon0\
          libx11-6\
          libxcomposite1\
          libxdamage1\
          libxext6\
          libxfixes3\
          libxrandr2\
          libgbm1\
          libpango-1.0-0\
          libcairo2\
          libasound2\
          libatspi2.0-0 -y\
    && rm -rf /var/lib/apt/lists/*

COPY --from=build /arknights_bot /root/arknights_bot
CMD ["/root/arknights_bot"]
