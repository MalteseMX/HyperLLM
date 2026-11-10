# 后端本地配置

Admin、Console、Gateway 和 Worker 启动时会读取 `.env`。从当前工作目录开始，
依次查找当前目录和两级父目录中的文件，使用找到的第一个文件。因此，从仓库根目录、
`backend` 目录或 `backend` 下的服务目录启动时，都可以使用仓库根目录的 `.env`。
没有 `.env` 时，服务使用已有环境变量和默认配置。

可以复制仓库根目录的 `.env.example` 为 `.env`，再按本地环境填写。文件使用 UTF-8，
每行一个 `NAME=value`，支持空行、`#` 注释、`export NAME=value`、单引号和双引号。
未加引号的值中，空白字符之后的 `#` 开始注释。双引号支持 `\n`、`\r`、`\t`、
`\\` 和 `\"` 转义。每个值写在一行。Spring 配置中的 `${...}` 占位符仍会解析。

命令行参数、Java 系统属性和进程环境变量优先于 `.env`，`.env` 优先于应用配置文件。
配置在启动时读取，修改后需要重启相应服务。`.env` 已由 Git 忽略，示例文件中只填写
示例值，不要将真实凭据提交到仓库。

`HYPERLLM_CREDENTIAL_KEY` 是 Base64 编码的 32 字节密钥。Admin、Console 和
Gateway 需要使用同一个密钥，才能分别处理两步验证密钥和供应商凭据。已有加密数据时，
重启服务须继续使用原密钥。

Gateway 上游连接池支持通过环境变量调整：

- `HYPERLLM_UPSTREAM_MAX_CONNECTIONS`（默认 `512`）：上游 Reactor Netty 连接池最大连接数；
- `HYPERLLM_UPSTREAM_PENDING_ACQUIRE_TIMEOUT`（默认 `10s`）：等待可用上游连接的超时时间。
