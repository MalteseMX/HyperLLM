# hyperllm-common

只放真正跨模块、且不属于某一个 API 应用的共享类型。API 错误码、响应体、
异常处理器和请求 ID 不再抽象到 common，而是由 admin、console 各自持有。

## 包结构

```text
common
├── logging      LogFields、LogContext
├── pagination   PageRequest、PageResult、SortOrder
├── crypto       ApiKeyGenerator、CredentialCipher
├── redis        RedisKeys
├── kafka        KafkaTopics、KafkaConsumerGroups、KafkaPartitionKeys
└── event        EventEnvelope、EventType、EventProducer、SchemaVersion
```

## API 契约归属

- `admin`：
  - `admin/error`：ErrorCode、FieldError、ApiException
  - `admin/response`：ApiResponse
  - `admin/exception`：GlobalExceptionHandler
  - `admin/web`：RequestId、RequestIdFilter、AdminResponses
- `console`：
  - `console/error`、`console/response`、`console/exception`、`console/web`
  结构相同。

这样 admin 和 console 可以独立演进错误码、响应体和异常映射，不需要为了
“复用”把它们强行放进 common。

## 依赖

common 只依赖 JDK 和 slf4j，不依赖 Spring、Redis、Kafka、jOOQ、Jackson。
