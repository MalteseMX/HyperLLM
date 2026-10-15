# hyperllm-common

跨模块共享的基础约定，包括 API 请求/响应、异常处理、日志、分页、Redis、
Kafka 和事件 envelope。按职责分包，不把不同关注点混在一个 `api` 包里。

## 包结构

```text
common
├── logging      LogFields、LogContext
├── error        ErrorCode、FieldError、ApiException
├── response     ApiResponse
├── pagination   PageRequest、PageResult、SortOrder
├── web          RequestId、GlobalExceptionHandler
├── redis        RedisKeys
├── kafka        KafkaTopics、KafkaConsumerGroups、KafkaPartitionKeys
└── event        EventEnvelope、EventType、EventProducer、SchemaVersion
```

## API 请求/响应

- `logging`：MDC/结构化日志字段名和可关闭的日志作用域。
- `error`：统一错误码、字段错误、预期业务异常。
- `response`：统一 API 响应体，控制面成功和失败都用 `ApiResponse`；
  数据面可以复用它处理传输层失败，再按下游协议映射成 OpenAI/Anthropic
  error JSON。
- `pagination`：分页参数、分页结果、排序参数。
- `web`：请求 ID 和全局异常处理器。
- `GlobalExceptionHandler` 同时适用于控制面和数据面，处理 `ApiException`、
  参数校验失败、请求体解析失败、缺失参数和未知异常；未知异常不向客户端
  泄露堆栈。

### 统一响应体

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

## Redis

`RedisKeys` 只负责命名，不定义 TTL、Lua 脚本或业务状态：

- `hyperllm:{env}:auth:key:{keyHash}`
- `hyperllm:{env}:rate:{scope}:{id}:{window}`
- `hyperllm:{env}:wallet:{workspaceId}:available`
- `hyperllm:{env}:hold:{requestId}`
- `hyperllm:{env}:config:snapshot:current`
- `hyperllm:{env}:config:snapshot:{version}`

## Kafka

- `KafkaTopics`：`usage`、`billing`、`config`、`audit`、`health` 五个 v1 topic。
- `KafkaConsumerGroups`：`hyperllm.{service}.{topic}`。
- `KafkaPartitionKeys`：wallet、workspace、provider、fixed 分区键。
- `event`：应用事件的统一 envelope；Debezium 原始变更事件不强行套该 envelope。

## 依赖

common 直接依赖 Spring Web、Spring Context、Jakarta Validation 和 Servlet API，
因此控制面和数据面都可以注册 `GlobalExceptionHandler`。协议层如果需要保持
最小依赖，应在模块边界自行控制，而不是让 common 把异常处理器做成不可用。

不放：

- domain 实体、repository、协议 wire DTO；
- Lua 脚本、TTL 数值、限流算法；
- Debezium connector 配置。
