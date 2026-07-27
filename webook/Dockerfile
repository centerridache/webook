# 基础镜像
FROM ubuntu:latest

# 把编译后的可执行文件复制到镜像中，放到工作目录
COPY webook /app/webook
# 工作目录
WORKDIR /app
# CMD 也可以，启动命令，也可以使用 ENTRYPOINT，ENTRYPOINT 是最佳实践
ENTRYPOINT ["/app/webook"]
