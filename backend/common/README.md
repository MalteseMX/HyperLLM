# hyperllm-common

控制面共享基础约定。按职责分包，不再把路径、错误、分页、日志混在一个
`api` 包里。

## 包结构

```text
common
├── logging      LogFields、LogContext
├── error        ErrorCode、FieldError、ApiException
├── response     ApiResponse
├── pagination   PageRequest、PageResult、SortOrder
└── web          RequestId、GlobalExceptionHandler
```

## 职责

- `logging`：控制面 MDC/结构化日志字段名，以及可关闭的 MDC 作用域。
- `error`：统一错误码、字段错误、业务异常。
- `response`：统一控制面响应体，成功和失败都使用 `ApiResponse`。
- `pagination`：分页参数、分页结果、排序参数。
- `web`：请求 ID 和全局异常处理器。
- `GlobalExceptionHandler` 处理 `ApiException`、参数校验失败、请求体解析失败、
  缺失参数和未知异常；未知异常不向客户端泄露堆栈。

## 统一响应体

```text
{
  "code": "ok" | "<error_code>",
  "message": "success" | "<human readable>",
  "data": <object|null>,
  "errors": [{ "field": "...", "code": "...", "message": "..." }],
  "requestId": "..."
}
```

成功时 `code=ok`，`errors=[]`；失败时 HTTP status 取 `ErrorCode.httpStatus()`，
`code` 取 `ErrorCode.code()`。

## 依赖边界

common 自身仍以纯 JDK 为主。只有 `web` 包需要 Spring Web / Validation，相关
依赖以 `optional` 引入：

- 控制面 Web 应用（admin、console）需要扫描 `app.maltese.hyperllm.common.web`
  或显式导入 `GlobalExceptionHandler`；
- gateway 是 WebFlux，是否启用该 advice 由 gateway 自己决定；
- worker、protocol 不依赖 Spring Web，也不会加载该异常处理器。

不放：

- `X-Api-Key`、`X-RateLimit-*` 等数据面请求头；
- Redis key、Kafka topic、Debezium connector；
- domain 实体、repository、协议 wire DTO。
