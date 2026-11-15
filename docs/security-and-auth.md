# 安全、认证密码学与多租户 RBAC 实现指南

本文档规定 `backend/internal/crypto`（第 1 层密码学核）以及 `backend/internal/service/{auth,tenant,audit}` 的认证鉴权、双因素登录状态机、敏感凭据加密、数据面 API Key 生命周期、Admin 平台权限、Console 工作区三级 RBAC 与操作审计的具体 Go 实现方法。

---

## 1. 密码学原语实现规范（`backend/internal/crypto`）

所有随机数生成**必须且只能**使用标准库 `crypto/rand`（CSPRNG），严禁使用 `math/rand`。

### 1.1 密码哈希（`PasswordHasher`）

- **算法参数**：`PBKDF2-HMAC-SHA256`（`golang.org/x/crypto/pbkdf2`），迭代次数 `210,000`，随机盐长度 `16` 字节，派生密钥长度 `32` 字节（256 bits）。
- **编码存储格式**：
  ```text
  pbkdf2$<iterations>$<base64_std_salt>$<base64_std_hash>
  ```
- **校验逻辑**：解析编码字符串提取迭代次数、盐与期望摘要，重新派生实际摘要后，使用 `crypto/subtle.ConstantTimeCompare(expected, actual) == 1` 进行常量时间比对，防止时序侧信道攻击。

### 1.2 敏感凭据加密（`CredentialCipher` — AES-256-GCM）

用于加密数据库中的 **TOTP 密钥**（`*_credential.totp_secret_ciphertext`）与 **上游供应商 API 凭据**（`provider.credential_ciphertext`）。

- **密钥注入与多版本支持**：
  - 主密钥由环境变量 `HYPERLLM_CREDENTIAL_KEY` 提供（Base64 标准编码的 **32 字节**原始密钥），当前版本号由 `HYPERLLM_CREDENTIAL_KEY_VERSION` 提供（默认 `"v1"`）。
  - 可选支持 `HYPERLLM_CREDENTIAL_PREVIOUS_KEYS`（格式 `v0:<base64>,...`）构成内存只读密钥环：加密一律使用当前版本密钥，解密按记录保存的 `key_version` 查找对应密钥，支持无停机密钥轮换。
- **加解密二进制布局**：
  1. 每次调用 `Encrypt(plaintext string)` 从 `crypto/rand` 生成全新的 **12 字节**随机 Nonce（IV）；
  2. 使用 `aes.NewCipher(key)` + `cipher.NewGCM(block)`（16 字节认证 Tag）执行 `gcm.Seal(nonce, nonce, []byte(plaintext), nil)`，得到字节序列 `nonce[12] || ciphertext[N] || tag[16]`；
  3. 对完整字节序列做标准 Base64 编码，返回 `(ciphertextBase64, currentKeyVersion)`；
  4. 解密时先核对 `keyVersion` 存在于密钥环，Base64 解码后校验总字节长度 `> 12 + 16`，切分前 12 字节作为 Nonce 调用 `gcm.Open` 验证完整性并还原明文。
- **未配置密钥降级规则**：若服务启动时未配置 `HYPERLLM_CREDENTIAL_KEY`，不涉及加解密的普通接口可正常提供服务，但触发 TOTP 绑定/校验、供应商凭据写入或网关解密含凭据路由时，必须明确返回 `503 service_unavailable`（而非 `panic`）。

### 1.3 RFC 6238 TOTP 二步验证（`TOTP`）

- **密钥生成**：生成 `20` 字节（160 bits）`crypto/rand` 随机字节，使用 **RFC 4648 标准 Base32 大写无填充（`base32.StdEncoding.WithPadding(base32.NoPadding)`）** 编码为字符串。
- **配网 URI 格式**：
  ```text
  otpauth://totp/{url_encoded_issuer}:{url_encoded_email}?secret={base32_secret}&issuer={url_encoded_issuer}&algorithm=SHA1&digits=6&period=30
  ```
  其中 Admin 端 `issuer` 为 `"HyperLLM Admin"`，Console 端 `issuer` 为 `"HyperLLM Console"`。
- **动态码计算与窗口容差**：
  - 时间步计数：`counter = unixSeconds / 30`；
  - 校验时依次测试 `offset ∈ {-1, 0, +1}`（覆盖前后 30 秒时钟漂移），必须先校验输入 `code` 恰好为 6 位十进制数字；
  - 单步计算：将 `counter + offset` 按大端序编码为 8 字节 `buf`，计算 `mac := HMAC-SHA1(base32DecodedSecret, buf)`（20 字节），取动态截断偏移 `off := mac[19] & 0x0f`，提取 31 位无符号整数：
    ```go
    bin := (uint32(mac[off]&0x7f) << 24) |
           (uint32(mac[off+1]) << 16) |
           (uint32(mac[off+2]) << 8) |
           (uint32(mac[off+3])
    otp := fmt.Sprintf("%06d", bin%1_000_000)
    ```
  - 使用 `subtle.ConstantTimeCompare` 比对用户提交的 6 位验证码。

### 1.4 一次性恢复码（`RecoveryCodes`）

- **规格**：每次启用确认 TOTP 或重新生成恢复码时，整批生成 **10 个**恢复码，每个长度 **10 字符**。
- **无模偏差字符集**：采用 32 字符去易混字母数字表：
  ```go
  const recoveryAlphabet = "ABCDEFGHJKLMNPQRSTUVWXYZ23456789" // 长度恰好为 32 (2^5)
  ```
  由于字符集长度恰好为 $2^5 = 32$，直接对每个 `crypto/rand` 随机字节取 `recoveryAlphabet[b & 0x1f]` 即具备严格均匀分布（零模偏差）。
- **存储与核销**：数据库 `recovery_codes` JSONB 列仅保存各恢复码的 **SHA-256 小写十六进制摘要字符串数组**；用户使用恢复码登录时，对 `strings.ToUpper(strings.TrimSpace(input))` 计算 SHA-256，在行锁（`SELECT ... FOR UPDATE`）保护下匹配并从数组中删除该哈希后写回数据库，确保严格单次消费。

### 1.5 会话 Token 与数据面 API Key 生成

- **控制面会话 Token（`Tokens`）**：每次生成 `32` 字节 `crypto/rand` 随机数据，采用 `base64.RawURLEncoding` 编码为 43 字符无填充字符串；数据库 `*_session` 表仅保存其 `SHA-256` 小写十六进制哈希。
- **数据面 API Key（`APIKeyGenerator`）**：
  - 格式固定为：`sk-` + **48 位** `[a-z0-9]`（总长 51 字符），展示前缀 `key_prefix` 取前 **12 字符**（即 `sk-` + 前 9 位随机字符），入库 `key_hash` 为完整 51 字符明文的 `SHA-256` 小写十六进制摘要。
  - **拒绝采样消除模偏差**：字符表 `abcdefghijklmnopqrstuvwxyz0123456789` 长度为 `36`，`256 - (256 % 36) = 252`。从 `crypto/rand` 批量读取随机字节，**仅保留 `< 252` 的字节 `b`** 映射为 `alphabet[b % 36]`，丢弃 `>= 252` 的字节直到填满 48 位。

---

## 2. 控制面登录、锁定与会话状态机（`internal/service/auth`）

Admin 与 Console 共用 `internal/service/auth` 认证编排逻辑（通过仓储接口分别操作 `admin_*` 与 `user_*` 三张表），默认会话有效期配置：
- `AccessTTL`：`15m`
- `RefreshTTL`：`7d`（`168h`）
- `MaxFailedAttempts`：`5` 次
- `LockDuration`：`15m`

```mermaid
sequenceDiagram
    participant C as 前端浏览器
    participant S as AuthService (Admin/Console)
    participant DB as PostgreSQL

    C->>S: POST /auth/login {email, password}
    S->>DB: 按归一化邮箱查询账号 + 凭据
    Note over S: 1. 校验 status == 'active'<br/>2. 校验 locked_until <= now()<br/>3. PBKDF2 校验 password
    alt 密码错误
        S->>DB: failed_attempts + 1 (达阈值则设 locked_until)
        S-->>C: 401 unauthenticated
    else 密码正确 且 totp_enabled == true 且未传验证码
        Note over S: 不创建会话，不增加 failed_attempts!
        S-->>C: 428 second_factor_required
        C->>S: POST /auth/login {email, password, totp_code | recovery_code}
        alt 二步验证码或恢复码无效
            S->>DB: failed_attempts + 1 (达阈值则设 locked_until)
            S-->>C: 401 unauthenticated
        else 校验通过 (恢复码则原子核销)
            S->>DB: 清零 failed_attempts + 插入 session(哈希对)
            S-->>C: 200 {access_token, refresh_token, ...}
        end
    else 密码正确 且 totp_enabled == false
        S->>DB: 清零 failed_attempts + 插入 session(哈希对)
        S-->>C: 200 {access_token, refresh_token, ...}
    end
```

### 2.1 邮箱归一化与 Bootstrap 初始化

- 所有邮箱入库与查询前统一执行 `strings.ToLower(strings.TrimSpace(email))` 并校验基本格式（含单个 `@`、非空本地部分与域名部分）。
- `admin` 服务启动时若检测到环境变量 `HYPERLLM_BOOTSTRAP_ADMIN_EMAIL` 与 `HYPERLLM_BOOTSTRAP_ADMIN_PASSWORD` 均非空：在事务内检查该邮箱是否已存在，不存在则创建 `role = 'super_admin'` 的 `admin_account` 及对应的 `admin_credential`。

### 2.2 Refresh Token 单次轮换（Rotation）

`POST /auth/refresh` 接收 `{ "refresh_token": "..." }`：
1. 计算 SHA-256 哈希并在事务内锁定匹配 `refresh_token_hash` 的 `*_session` 行；
2. 校验 `revoked_at IS NULL`、`refresh_expires_at > now()` 且关联账号 `status == 'active'`；
3. 生成全新的一对 `(access_token, refresh_token)`，在同一行原地更新 `access_token_hash`、`refresh_token_hash`、`access_expires_at`、`refresh_expires_at`、`last_used_at = now()`（旧 Refresh Token 立即失效）；
4. 返回新 Token 对。

---

## 3. 平台与多租户 RBAC 权限矩阵及业务不变量

### 3.1 Admin 平台运营角色权限矩阵（`super_admin` vs `admin`）

| 操作域 | 具体动作 | `admin` | `super_admin` |
|---|---|:---:|:---:|
| 个人安全 | 登录、刷新、登出、绑定/确认自身 TOTP、重新生成恢复码、查看 `/admins/me` | 允许 | 允许 |
| 管理员账号 | 查看管理员列表与详情（`GET /admins`, `GET /admins/:id`） | 允许 | 允许 |
| 管理员账号 | **创建管理员、修改任意管理员角色/状态（`POST /admins`, `PATCH /admins/:id`）** | **拒绝 (`403`)** | **允许（受最后一名 `super_admin` 约束）** |
| 租户与工作区 | 用户、工作区（含 `zdr_enabled`）、成员、项目、API Key 查看与吊销 | 允许 | 允许 |
| 目录与路由 | 供应商、凭据旋转/清空、上游模型、模型组、对外模型、路由、价格版本 | 允许 | 允许 |
| 财务与风控 | 钱包开通/状态管理/人工调账/流水查看、请求日志与原文抽查（强制审计）、全局审计日志查询 | 允许 | 允许 |

> **最后一名活跃 `super_admin` 硬性不变量**：执行 `PATCH /v1/admin/admins/:id` 将某 `super_admin` 降级为 `admin` 或将状态改为非 `active` 时，必须在 PG 事务内锁定活跃 `super_admin` 记录计数；若剩余活跃 `super_admin` 总数 `<= 1`，立即拒绝并返回 **`422 unprocessable_entity`**（`"platform must retain at least one active super_admin"`）。

### 3.2 Console 工作区三级角色权限表（`internal/service/tenant`）

Console 所有归属工作区的资源操作，必须先校验当前登录用户属于该 `workspace_id` 的成员（否则返回 `403 forbidden`，工作区本身不存在返回 `404 not_found`）：

| 操作域 | 具体动作 | `member` | `admin` | `owner` |
|---|---|:---:|:---:|:---:|
| 工作区 | 查看工作区详情、成员列表、项目列表、钱包余额、请求日志 | 允许 | 允许 | 允许 |
| 工作区 | 修改工作区名称 / `slug` | 拒绝 | 允许 | 允许 |
| 成员管理 | 添加 `member` 或 `admin` 成员 | 拒绝 | 允许 | 允许 |
| 成员管理 | 调整 `member` $\leftrightarrow$ `admin` 角色、移除非 `owner` 成员 | 拒绝 | 允许 | 允许 |
| 成员管理 | **授予 `owner`、降级 `owner`、移除 `owner`** | 拒绝 | **拒绝** | **允许（受最后一名 Owner 约束）** |
| 项目管理 | 创建项目、修改项目名称 / `slug` / `status` | 拒绝 | 允许 | 允许 |
| API Key | 查看项目下的 API Key 列表、创建新 API Key、吊销 API Key | 拒绝 | 允许 | 允许 |

> **ZDR 策略开关权限边界**：工作区的 `zdr_enabled` 字段属于平台合规风控策略，**仅允许平台管理员在 Admin 控制面**创建或修改工作区时设置；Console 端的 `PATCH /v1/console/workspaces/:id` 只允许修改 `name` 和 `slug`，不得修改 `zdr_enabled` 或 `status`。

### 3.3 最后一名 Owner 硬性不变量

在执行「将某 `owner` 降级为 `admin`/`member`」或「移除某 `owner` 成员」（无论是通过 Console 还是通过 Admin）时，必须在同一数据库事务内对工作区行加锁（`SELECT id FROM workspace WHERE id = $1 FOR UPDATE` 串行化该工作区的成员变更）：
- 若当前 `role = 'owner'` 的成员总数 `<= 1`，立即拒绝并返回 **`422 unprocessable_entity`**（错误信息：`"workspace must retain at least one owner"`）。

### 3.4 数据面鉴权缓存主动失效规则

为避免 API Key 吊销或租户封禁后仍在 Redis 5 分钟缓存窗口内继续放行，以下控制面写操作在数据库事务提交后**必须同步清理对应 Redis 键**：
1. **Console / Admin 吊销 API Key**：根据该记录的 `key_hash` 立即执行 `DEL hyperllm:{env}:auth:key:{key_hash}`；
2. **Admin / Console 归档项目（`status = 'archived'`）**：查询该项目下全部 `status = 'active'` 的 `api_key.key_hash`，通过 Redis Pipeline 批量执行 `DEL`；
3. **Admin 修改 Workspace 状态（如改为 `suspended`/`closed`）或切换 `zdr_enabled`**：利用 `api_key_workspace_active_idx` 查询该工作区下全部活跃 `api_key.key_hash`，通过 Redis Pipeline 批量执行 `DEL`；
4. **Admin 修改 Wallet 状态（`PATCH /v1/admin/workspaces/:workspace_id/wallet`）**：同样批量 `DEL` 所属工作区的活跃 API Key 鉴权缓存。

---

## 4. 全量操作审计实现规范（`internal/service/audit`）

1. **同事务原子写入**：所有 Admin 与 Console 的增、删、改动作，以及 Admin 查阅归档原文动作（`action = "view_payload"`），必须调用统一的 `AuditRecorder.RecordTx(ctx, qtx, entry)`（底层调用 `sqlc` 生成的 `qtx.InsertAuditLog`）**在业务变更所在的同一个 PostgreSQL 事务中写入 `audit_log`**（查阅原文无业务写事务时直接单条写入，写入成功才返回原文响应）。
2. **标准字段填充约定（JSON 全 `snake_case`）**：
   - `actor_admin_id` 与 `actor_user_id` 严格二选一（系统自动任务两者均为 `NULL`）；
   - `action` 标准取值：`"create"`、`"update"`、`"delete"`、`"revoke"`、`"rotate"`、`"adjust"`、`"view_payload"`；
   - `object_type` 标准取值：`"admin_account"`、`"user_account"`、`"workspace"`、`"workspace_member"`、`"project"`、`"api_key"`、`"provider"`、`"provider_model"`、`"model_group"`、`"downstream_model"`、`"route"`、`"price_version"`、`"wallet"`、`"request_log"`；
   - `before_json` / `after_json`：所有键名统一 `snake_case`，**严禁写入任何明文或密文密钥、密码哈希、TOTP 密钥或恢复码**（例如 `provider` 只记录 `"has_credential": true/false`；`api_key` 只记录 `"key_prefix"`，绝不记录明文或 `key_hash`）；
   - `ip`：优先提取反向代理受信 `X-Forwarded-For` 首地址或 `net.SplitHostPort(r.RemoteAddr)`，解析为合法 IP 后存入 PostgreSQL `inet` 列（解析失败则置 `NULL`，不得导致业务事务报错）。
