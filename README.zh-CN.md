# iget

[English](./README.md)

`iget` 是 `image get` 的缩写。

`iget` 是一个面向 Docker Hub 的命令行工具，用来按镜像 manifest 描述并发下载 blob，在本地重建 OCI image layout，导出可供 Docker 使用的 `tar.gz`，并校验下载结果是否与远端镜像描述一致。

命令行层基于 `cobra` 构建，当前保留了 `iget <image>` 的简洁用法，同时支持显式子命令，方便后续继续扩展 `verify`、`save`、`login` 等能力。

此外，`iget` 会从 `~/.iget/iget.config.json` 读取默认配置。你可以直接编辑这个文件，也可以通过 `iget config` 子命令查看和修改。

当前版本适合做两类事情：

- 研究 Docker 镜像拉取流程
- 拉取并校验公开镜像的 manifest、config 和 layer

## 快速开始

安装说明：

前提条件：源码安装和 `go install` 方式需要 Go `1.25.0+`。

1. 源码安装：

```bash
git clone https://github.com/photowey/iget.git
cd iget
make build
```

2. 使用 `go install` 安装：

```bash
go install github.com/photowey/iget@latest
```

3. 在 [Releases](https://github.com/photowey/iget/releases) 页面下载对应操作系统和架构的预编译二进制，解压后将 `iget` 放到你的 `PATH` 中。

当前仓库内直接构建：

```bash
go build
```

运行：

```bash
iget [flags] <image>
iget pull [flags] <image>
iget config
iget config set pull.platform=linux/arm64
```

示例：

```bash
iget busybox:1.36
iget pull busybox:1.36
iget config
iget config set pull.concurrency=8
iget library/busybox:1.36
iget hello-world.latest
iget --platform linux/arm64 docker.io/library/alpine:3.20
iget --output path/to/images/busybox library/busybox:latest
```

## 开发

常用本地命令：

```bash
make help
make fmt
make lint
make test
make check
make build
```

说明：

- `make check` 会执行本地质量门禁
- `make lint` 会运行 `golangci-lint`
- `make build` 会构建本地二进制，并支持注入版本信息

## 配置文件

默认配置文件路径：

```text
~/.iget/iget.config.json
```

如果文件不存在，`iget config` 会直接打印默认值；`iget config set ...` 会自动按默认值创建配置文件并写入更新后的内容。

默认内容示例：

```json
{
  "schemaVersion": 1,
  "network": {
    "proxy": ""
  },
  "pull": {
    "platform": "linux/amd64",
    "concurrency": 8,
    "timeout": "30m",
    "output": ""
  }
}
```

实际生成的 `pull.concurrency` 会随机器变化。
如果配置文件没有显式设置，`iget` 会使用 `max(runtime.NumCPU(), 8)`。
上面的 JSON 片段里写 `8` 只是示例值。

查看配置：

```bash
iget config
```

设置配置：

```bash
iget config set pull.platform=linux/arm64
iget config set pull.concurrency=8
iget config set pull.timeout=30m
iget config set pull.output=/path/to/images/iget
iget config set network.proxy=http://127.0.0.1:7890
```

当前支持的配置键：

- `network.proxy`
- `pull.platform`
- `pull.concurrency`
- `pull.timeout`
- `pull.output`

超时说明：

- `pull.timeout` 同时控制整体拉取 deadline 和 blob 下载时使用的 HTTP 请求超时
- 设置 `pull.timeout=0` 可完全禁用超时

代理说明：

- `network.proxy` 需要填写完整 URL，例如 `http://127.0.0.1:7890`
- 配置后，`iget` 发往 Docker Hub 的请求会通过该代理发送
- 留空时，`iget` 保持 Go 默认 HTTP 客户端行为

## 支持的镜像格式

当前支持以下输入形式：

- `image:tag`
- `vendor/image:tag`
- `vendor/image.tag`
- `docker.io/vendor/image:tag`

说明：

- `busybox:1.36` 会自动补全为 `library/busybox:1.36`
- `hello-world.latest` 会被解析为 `library/hello-world:latest`
- 如果 tag 本身包含多个点，建议优先使用标准格式 `image:tag`
- 当前还不支持 `image@sha256:...` 这种 digest 引用

## 核心能力

- 默认从 Docker Hub 拉取公开镜像
- 支持解析多架构 manifest list
- 支持通过 `--platform` 选择目标平台
- 支持并发下载 config 和 layer blob
- 支持输出清晰的拉取进度，包括总层数和每个 blob 的完成情况
- 在交互终端中支持基于 Bubble Tea 的每层进度条 TUI
- 下载后输出标准 OCI image layout
- 导出可被 `docker load -i` 直接加载的 `tar.gz`
- 对每个 blob 做 `sha256` 和大小校验
- 对最终 manifest digest 做远端一致性校验

## 命令参数

参数同时适用于 `iget <image>` 和 `iget pull <image>`。

如果命令行没有显式传入这些参数，就会自动回退到配置文件中的值。

- `--platform`
  目标平台，格式为 `os/arch` 或 `os/arch/variant`，默认值是 `linux/amd64`
- `--concurrency`
  最大并发下载数；如果配置文件没有显式设置，则默认值是 `max(runtime.NumCPU(), 8)`
- `--output`
  输出目录，默认值是 `dist/<repo>_<tag>_<platform>`；对于 Docker Hub 官方镜像，生成名称时会去掉 `library/` 前缀，例如 `busybox_1_36_linux_amd64`
- `--timeout`
  整体拉取超时时间，同时也作为 blob 下载 HTTP 超时；默认值是 `30m`，设置为 `0` 可禁用超时

## 版本信息

`iget` 通过内部版本模块注入构建元数据。

你可以通过下面的命令查看版本：

```bash
iget --version
```

CI 和 release 构建会注入：

- `VERSION`
- `COMMIT`
- `BUILD_TIME`

相关运行时代码位于 [internal/version](./internal/version)。

## 工作流程

执行一次 `iget` 时，程序会按下面的顺序工作：

1. 解析镜像引用，得到仓库名和 tag。
2. 向 Docker Hub 申请匿名拉取 token。
3. 拉取 manifest 或 manifest list。
4. 如果是多架构镜像，按 `--platform` 选出目标 manifest。
5. 并发下载 config 和所有 layer blob。
6. 将 manifest、config、layer 写入本地 OCI layout。
7. 校验本地 blob digest 和远端 descriptor 是否一致。

## 输出结果

当前拉取完成后会产出两类结果：

- 一个 OCI image layout 目录
- 一个可被 `docker load -i` 直接加载的 Docker 兼容 `tar.gz`

目录示例：

```text
dist/
  busybox_latest_linux_amd64-image.tar.gz
  busybox_latest_linux_amd64/
    blobs/
      sha256/
        <manifest>
        <config>
        <layer-1>
        <layer-2>
    index.json
    oci-layout
    metadata.json
```

关键文件说明：

- `busybox_latest_linux_amd64-image.tar.gz`
  Docker 兼容归档，可直接通过 `docker load -i` 加载
- `blobs/sha256/*`
  manifest、config、layer 的原始内容
- `index.json`
  OCI 入口索引，指向被选中的 manifest
- `oci-layout`
  OCI image layout 版本信息
- `metadata.json`
  本次拉取的摘要信息，包括来源、平台、digest、blob 列表和校验结果

## 校验逻辑

当前版本会做四层校验：

1. blob 校验
   每个 config 和 layer 下载完成后，校验本地文件大小和 `sha256` 是否与 manifest descriptor 一致。
2. manifest 校验
   manifest 落盘后，再校验本地 manifest digest 是否与 Docker Hub 返回的 `Docker-Content-Digest` 或选中的 descriptor digest 一致。
3. archive 校验
   导出 Docker 兼容 `tar.gz` 后，再校验归档内的 repo tag、config 路径、layer 路径以及文件 digest 是否正确。
4. archive 文件 digest
   `iget` 会计算导出归档文件本身的 `sha256`，并把结果写入 `metadata.json` 和最终摘要。

## 当前限制

- 只支持 Docker Hub 公开镜像的匿名拉取
- 还不支持私有仓库认证
- 还不支持 digest 形式的镜像引用
- 当前拉取流程仍然以 OCI image layout 作为中间真值
- 当前做的是“按 manifest 重建镜像内容”，不是运行时意义上的 rootfs 合层

## 适合继续扩展的方向

- 支持用户名密码或 access token 认证
- 支持 `image@sha256:...` 引用
- 增加下载进度、重试和断点续传
- 增加更完整的集成测试

## CI 与发布

当前仓库已经包含 GitHub Actions 工作流：

- `.github/workflows/ci.yml`
  用于 push 和 pull request 的质量检查、lint 和构建矩阵
- `.github/workflows/release.yml`
  在推送 `v*` tag 时触发，构建发布产物、生成校验和并发布 GitHub Release
