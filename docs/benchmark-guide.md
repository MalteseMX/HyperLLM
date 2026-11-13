# HyperLLM Gateway Linux 服务器压测指南

本指南面向**一台 Linux 服务器（拥有 `root` 权限）**，提供从零开始搭建环境、内核与限额调优、部署基础设施、初始化数据、构建组件、执行严格资源隔离压测（默认 **4C8G**）以及采集分析 JFR / `async-profiler` 火焰图 / GC 日志的完整可复制操作手册。

---

## 0. 压测拓扑与目标模型

### 0.1 推荐拓扑

| 拓扑模式 | 宿主机建议规格 | 隔离方式 |
|---|---|---|
| **单机隔离压测（最常用）** | ≥ 12 核 CPU、≥ 16 GB 内存、**独立 NVMe SSD** | Gateway 通过 `systemd-run --scope`（cgroup v2）+ `taskset` 锁死在 **cores `0-3`、400% CPU、8G 内存、0 Swap**；Mock Upstream、Load Client、Worker 及 5 个中间件容器全部绑定到剩余核心（如 `4-15`） |
| **多机生产级压测** | 网关机 4C8G + 压测/中间件机 ≥ 8C16G（建议 ≥ 10Gbps 内网） | 网关机独占整机 4C8G；压测机跑 `upstream` + `load` + 中间件（详见第 6.4 节） |

> **磁盘铁律**：数据库（Postgres / Redis / ClickHouse / RustFS）、Gateway 归档本地暂存目录（`HYPERLLM_ARCHIVE_SPOOL_DIR`）与计费 WAL（`billing-wal-path`）**严禁放在 `/tmp`**（Linux 默认常将 `/tmp` 挂载为内存盘 `tmpfs`，会偷偷吃掉宿主机 RAM 并掩盖真实磁盘 IO）。务必放到真实 NVMe 分区。

### 0.2 默认基准压测负载模型

* **协议转换**：入站 Anthropic `/v1/messages` → 出站 OpenAI `/v1/chat/completions`
* **单请求规模**：模拟 `100,000` input tokens（约 `400,095` 字节 UTF-8 JSON），`1,000` output tokens，`5 tok/frame`，目标输出速率 `200 tok/s`（即每条流 `40 frames/s`，单流持续约 `5s`）
* **归档开关**：`HYPERLLM_ARCHIVE_ENABLED=true`（微块 Zstd Level 1，2MB / 50ms 攒批，64MB 队列上限）
* **核心验收目标（SLA）**：
  - `TTFT`（`first_content`）**p99 ≤ 500 ms**
  - 单流持续输出速率 `decode_tps` 保持在 **≈ 200 tok/s**
  - **0 错误、0 OOM Kill、0 Full GC、0 归档丢弃**

---

## 1. 基础环境与软件安装（root）

以 `root` 身份登录服务器。以下步骤分别给出 **Ubuntu / Debian** 与 **Rocky / RHEL / Fedora** 命令。

### 1.1 检查内核、CPU、内存与磁盘

```bash
uname -r                  # 建议 >= 5.10（支持 io_uring 与 cgroup v2）
nproc                     # 记录总核数 N，单机压测建议 N >= 12
free -h                   # 确认内存 >= 16G（单机）或 8G（独立网关机）
df -hT                    # 确认 NVMe 数据盘挂载点及文件系统，避开 tmpfs
cat /sys/fs/cgroup/cgroup.controllers  # 应包含 cpu memory io
```

下文约定工作目录与 NVMe 数据目录环境变量（可按实际挂载盘调整）：

```bash
export REPO_DIR=/opt/HyperLLM
export NVME_DIR=/data/hyperllm-bench   # 确保该路径位于真实 NVMe 磁盘而非 tmpfs
mkdir -p "$NVME_DIR"
```

### 1.2 安装基础系统工具

**Ubuntu / Debian**：
```bash
apt-get update
apt-get install -y \
  git curl wget tar ca-certificates gnupg lsb-release \
  sysstat util-linux iproute2 procps python3 openssl
```

**Fedora / RHEL / Rocky Linux**：
```bash
dnf install -y \
  git curl wget tar ca-certificates \
  sysstat util-linux iproute procps-ng python3 openssl
```

> `sysstat` 提供 `pidstat`，`util-linux` 提供 `taskset`，`iproute2` 提供 `ss`。

### 1.3 安装 Docker Engine 与 Docker Compose v2

**Ubuntu / Debian**：
```bash
install -m 0755 -d /etc/apt/keyrings
curl -fsSL https://download.docker.com/linux/$(. /etc/os-release && echo "$ID")/gpg \
  -o /etc/apt/keyrings/docker.asc
chmod a+r /etc/apt/keyrings/docker.asc
echo \
  "deb [arch=$(dpkg --print-architecture) signed-by=/etc/apt/keyrings/docker.asc] \
  https://download.docker.com/linux/$(. /etc/os-release && echo "$ID") \
  $(. /etc/os-release && echo "$VERSION_CODENAME") stable" \
  > /etc/apt/sources.list.d/docker.list
apt-get update
apt-get install -y docker-ce docker-ce-cli containerd.io docker-compose-plugin
systemctl enable --now docker
```

**Fedora / RHEL / Rocky Linux**：
```bash
dnf config-manager --add-repo https://download.docker.com/linux/centos/docker-ce.repo
dnf install -y docker-ce docker-ce-cli containerd.io docker-compose-plugin
systemctl enable --now docker
```

验证：
```bash
docker version && docker compose version
```

### 1.4 安装 OpenJDK（推荐 OpenJDK 25，最低要求 JDK 21）

项目字节码目标为 Java 21；推荐使用 **OpenJDK 25**（原生支持分代 ZGC、性能最优，且 `jcmd` / `jfr` 开箱即用）。

```bash
# 以 Linux x86_64 安装 Temurin / OpenJDK 25 为例（arm64 将 x64 替换为 aarch64）
mkdir -p /opt/jdk
curl -fsSL "https://api.adoptium.net/v3/binary/latest/25/ga/linux/x64/jdk/hotspot/normal/eclipse" \
  -o /tmp/jdk25.tar.gz
tar -xzf /tmp/jdk25.tar.gz -C /opt/jdk --strip-components=1
rm -f /tmp/jdk25.tar.gz

cat > /etc/profile.d/java.sh <<'EOF'
export JAVA_HOME=/opt/jdk
export PATH="$JAVA_HOME/bin:$PATH"
EOF
source /etc/profile.d/java.sh

java -version
jcmd -h >/dev/null && jfr version
```

### 1.5 安装 Go 工具链

`benchmark/` 使用 Go 编写（`benchmark/go.mod` 指定较新 Go 版本，Go 1.21+ 支持 `GOTOOLCHAIN=auto` 自动拉取精确工具链）：

```bash
GO_VER=1.24.2
ARCH=$(dpkg --print-architecture 2>/dev/null || uname -m | sed 's/x86_64/amd64/;s/aarch64/arm64/')
curl -fsSL "https://go.dev/dl/go${GO_VER}.linux-${ARCH}.tar.gz" -o /tmp/go.tar.gz
rm -rf /usr/local/go
tar -C /usr/local -xzf /tmp/go.tar.gz
rm -f /tmp/go.tar.gz

cat > /etc/profile.d/go.sh <<'EOF'
export PATH="/usr/local/go/bin:$PATH"
export GOTOOLCHAIN=auto
EOF
source /etc/profile.d/go.sh

go version
```

### 1.6 安装 `async-profiler` 4.0

```bash
ASPROF_ARCH=$(uname -m | sed 's/x86_64/x64/;s/aarch64/arm64/')
mkdir -p /opt/async-profiler
curl -fsSL "https://github.com/async-profiler/async-profiler/releases/download/v4.0/async-profiler-4.0-linux-${ASPROF_ARCH}.tar.gz" \
  -o /tmp/asprof.tar.gz
tar -xzf /tmp/asprof.tar.gz -C /opt/async-profiler --strip-components=1
rm -f /tmp/asprof.tar.gz

/opt/async-profiler/bin/asprof --version
```

---

## 2. 操作系统内核、文件描述符与 Profiling 调优（root）

2000~5000 并发 SSE 流同时打开 **入站连接 + 出站连接 + Redis/Kafka/DB 连接**，极易触碰 Linux 默认的 `ulimit -n = 1024`、`somaxconn = 128/4096` 或本地端口耗尽。

### 2.1 内核网络与 Profiling 参数（`sysctl`）

```bash
cat > /etc/sysctl.d/99-hyperllm-bench.conf <<'EOF'
# 监听队列与网络积压
net.core.somaxconn = 65535
net.ipv4.tcp_max_syn_backlog = 65535
net.core.netdev_max_backlog = 65535

# 客户端临时端口范围与 TIME_WAIT 复用
net.ipv4.ip_local_port_range = 10240 65535
net.ipv4.tcp_tw_reuse = 1
net.ipv4.tcp_fin_timeout = 15

# 系统级文件句柄上限
fs.file-max = 2097152

# 允许 async-profiler 采集硬件 PMU 事件与内核栈符号
kernel.perf_event_paranoid = -1
kernel.kptr_restrict = 0
EOF

sysctl --system
```

### 2.2 文件描述符上限（`ulimit` & `systemd`）

```bash
cat > /etc/security/limits.d/99-hyperllm-bench.conf <<'EOF'
* soft nofile 1048576
* hard nofile 1048576
root soft nofile 1048576
root hard nofile 1048576
EOF

# 让 systemd-run 启动的 scope 也继承高 NOFILE 上限
mkdir -p /etc/systemd/system.conf.d
cat > /etc/systemd/system.conf.d/99-nofile.conf <<'EOF'
[Manager]
DefaultLimitNOFILE=1048576
EOF
systemctl daemon-reexec

# 当前 shell 立即生效
ulimit -n 1048576
ulimit -n
```

### 2.3 关闭 CPU 节能降频（可选，提升压测可复现性）

```bash
if [ -d /sys/devices/system/cpu/cpu0/cpufreq ]; then
  for g in /sys/devices/system/cpu/cpu*/cpufreq/scaling_governor; do
    echo performance > "$g" 2>/dev/null || true
  done
  cat /sys/devices/system/cpu/cpu0/cpufreq/scaling_governor
fi
```

### 2.4 验证 cgroup v2 资源隔离（root）

```bash
systemd-run --scope -p CPUQuota=400% -p MemoryMax=8G -p MemorySwapMax=0 \
  -- taskset -c 0-3 bash -c 'grep Cpus_allowed_list /proc/self/status'
```

看到 `Cpus_allowed_list: 0-3` 即说明 cgroup v2 CPU/内存硬限制与核绑定工作正常。

---

## 3. 拉取代码、配置 `.env` 与部署中间件（NVMe 落盘）

### 3.1 克隆代码并准备 `.env`

```bash
git clone <YOUR_REPO_URL> "$REPO_DIR"
cd "$REPO_DIR"

cp .env.example .env
CRED_KEY=$(openssl rand -base64 32)
cat >> .env <<EOF

HYPERLLM_CREDENTIAL_KEY=${CRED_KEY}
EOF
chmod 600 .env
```

### 3.2 创建 `docker-compose.override.yml`（NVMe 落盘 + 非网关核绑定）

根据机器实际核数，将 5 个中间件全部绑定到 `4-$(($(nproc)-1))`（避开 Gateway 独占的 `0-3`），并把所有持久化数据卷指向 `$NVME_DIR/data/`：

```bash
LAST_CORE=$(($(nproc) - 1))
OTHER_CORES="4-${LAST_CORE}"
mkdir -p "$NVME_DIR"/data/{postgres,redis,clickhouse,rustfs}

cat > "$REPO_DIR/docker-compose.override.yml" <<EOF
services:
  postgres:
    cpuset: "${OTHER_CORES}"
    volumes: !override
      - ${NVME_DIR}/data/postgres:/var/lib/postgresql
  redis:
    cpuset: "${OTHER_CORES}"
    volumes: !override
      - ${NVME_DIR}/data/redis:/data
  kafka:
    cpuset: "${OTHER_CORES}"
  clickhouse:
    cpuset: "${OTHER_CORES}"
    volumes: !override
      - ${NVME_DIR}/data/clickhouse:/var/lib/clickhouse
      - ./infra/clickhouse/init.sql:/docker-entrypoint-initdb.d/init.sql:ro
  rustfs:
    cpuset: "${OTHER_CORES}"
    volumes: !override
      - ${NVME_DIR}/data/rustfs:/data
EOF
```

> `docker-compose.override.yml` 已被 `.gitignore` 忽略，不会污染 Git 工作区。

### 3.3 启动基础设施并等待全部健康

```bash
cd "$REPO_DIR"
docker compose up -d

# 等待 5 个容器全部 healthy（约 20~40 秒）
for i in $(seq 1 60); do
  HEALTHY=$(docker compose ps --format json | python3 -c '
import sys, json
rows = [json.loads(l) for l in sys.stdin if l.strip()]
print(sum(1 for r in rows if r.get("Health") == "healthy"), len(rows))
')
  echo "healthy: $HEALTHY"
  [ "$HEALTHY" = "5 5" ] && break
  sleep 2
done
docker compose ps
```

---

## 4. 构建压测工具与后端运行包

### 4.1 编译 Go Mock Upstream 与 Load Client

```bash
mkdir -p "$REPO_DIR/out/bench/bin" "$REPO_DIR/out/bench/cp"
cd "$REPO_DIR/benchmark"
go build -o "$REPO_DIR/out/bench/bin/upstream" ./cmd/upstream
go build -o "$REPO_DIR/out/bench/bin/load" ./cmd/load
ls -lh "$REPO_DIR/out/bench/bin/"
```

### 4.2 编译后端并生成运行时完整 Classpath

本仓库模块为薄 JAR（非 fat jar），通过 Maven `install` + `dependency:build-classpath` 生成 `gateway.full.cp` 和 `worker.full.cp`（比直接 `mvnw spring-boot:run` 省去 Maven 进程开销且便于 `systemd-run` 精确控制 JVM 参数）：

```bash
cd "$REPO_DIR"
./backend/mvnw -f backend/pom.xml -pl gateway,worker -am install -DskipTests

# 导出外部依赖 classpath
./backend/mvnw -f backend/pom.xml -pl gateway dependency:build-classpath \
  -DincludeScope=runtime -Dmdep.outputFile="$REPO_DIR/out/bench/cp/gateway.deps.cp"
./backend/mvnw -f backend/pom.xml -pl worker dependency:build-classpath \
  -DincludeScope=runtime -Dmdep.outputFile="$REPO_DIR/out/bench/cp/worker.deps.cp"

# 拼接本地模块 JAR 与依赖 JAR（确保模块代码变动后重新 package 立即生效）
GW_MODS="$REPO_DIR/backend/gateway/target/hyperllm-gateway-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/common/target/hyperllm-common-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/domain/target/hyperllm-domain-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/persistence/target/hyperllm-persistence-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/protocol/target/hyperllm-protocol-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/migrations/target/hyperllm-migrations-1.0-SNAPSHOT.jar"

WK_MODS="$REPO_DIR/backend/worker/target/hyperllm-worker-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/common/target/hyperllm-common-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/domain/target/hyperllm-domain-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/persistence/target/hyperllm-persistence-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/protocol/target/hyperllm-protocol-1.0-SNAPSHOT.jar:\
$REPO_DIR/backend/migrations/target/hyperllm-migrations-1.0-SNAPSHOT.jar"

printf '%s:%s' "$GW_MODS" "$(cat "$REPO_DIR/out/bench/cp/gateway.deps.cp")" > "$REPO_DIR/out/bench/cp/gateway.full.cp"
printf '%s:%s' "$WK_MODS" "$(cat "$REPO_DIR/out/bench/cp/worker.deps.cp")" > "$REPO_DIR/out/bench/cp/worker.full.cp"
```

> 后续修改 Java 代码后，只需执行 `./backend/mvnw -f backend/pom.xml -pl gateway,worker -am package -DskipTests` 即可自动生效；仅当 `pom.xml` 增删第三方依赖时才需要重跑 `dependency:build-classpath`。

---

## 5. 初始化 Schema 与压测 Seed 数据

### 5.1 生成幂等 `seed.sql`

预设压测 API Key 为 `sk-bench000000000000000000000000000000000000000000000001`，其 SHA-256 十六进制摘要为 `fb516d6d70b81f55b018056bff8f091d8316350df7a75a55195d53f4b8fc7526`（可用 `printf '%s' 'sk-bench...' | sha256sum` 校验）。

```bash
cat > "$REPO_DIR/out/bench/seed.sql" <<'EOF'
INSERT INTO workspace (id, name, slug, status, zdr_enabled)
VALUES ('00000000-0000-0000-0000-00000000b001', 'Benchmark Workspace', 'benchmark-ws', 'active', false)
ON CONFLICT (slug) DO NOTHING;

INSERT INTO wallet (id, workspace_id, currency, status, balance, version)
VALUES ('00000000-0000-0000-0000-00000000b002', '00000000-0000-0000-0000-00000000b001', 'USD', 'active', 100000000.00000000, 0)
ON CONFLICT (workspace_id) DO UPDATE SET balance = 100000000.00000000;

INSERT INTO project (id, workspace_id, name, slug, status)
VALUES ('00000000-0000-0000-0000-00000000b003', '00000000-0000-0000-0000-00000000b001', 'Benchmark Project', 'benchmark-proj', 'active')
ON CONFLICT (workspace_id, slug) DO NOTHING;

INSERT INTO api_key (id, workspace_id, project_id, name, key_prefix, key_hash, status)
VALUES ('00000000-0000-0000-0000-00000000b004', '00000000-0000-0000-0000-00000000b001', '00000000-0000-0000-0000-00000000b003', 'Benchmark Key', 'sk-bench0000', 'fb516d6d70b81f55b018056bff8f091d8316350df7a75a55195d53f4b8fc7526', 'active')
ON CONFLICT (key_hash) DO NOTHING;

INSERT INTO provider (id, name, base_url, status)
VALUES ('00000000-0000-0000-0000-00000000b010', 'bench-upstream', 'http://127.0.0.1:9090', 'active')
ON CONFLICT (name) DO UPDATE SET base_url = 'http://127.0.0.1:9090', status = 'active';

INSERT INTO provider_model (id, provider_id, upstream_model, protocol, capabilities_json, status)
VALUES ('00000000-0000-0000-0000-00000000b011', '00000000-0000-0000-0000-00000000b010', 'benchmark', 'openai_chat', '{}'::jsonb, 'active')
ON CONFLICT (provider_id, protocol, upstream_model) DO UPDATE SET status = 'active';

INSERT INTO model_group (id, name, description, routing_strategy, status)
VALUES ('00000000-0000-0000-0000-00000000b020', 'benchmark-group', 'Benchmark group', 'priority_weighted', 'active')
ON CONFLICT (name) DO NOTHING;

INSERT INTO downstream_model (id, model_group_id, name, display_name, capabilities_json, status)
VALUES ('00000000-0000-0000-0000-00000000b021', '00000000-0000-0000-0000-00000000b020', 'benchmark', 'Benchmark Model', '{}'::jsonb, 'active')
ON CONFLICT (name) DO NOTHING;

INSERT INTO price_version (id, scope, downstream_model_id, currency, input_per_million, output_per_million, cache_read_per_million, cache_write_per_million, effective_at)
VALUES ('00000000-0000-0000-0000-00000000b030', 'downstream', '00000000-0000-0000-0000-00000000b021', 'USD', 1.0, 5.0, 0.1, 1.25, now() - interval '1 hour')
ON CONFLICT (id) DO NOTHING;

INSERT INTO route (id, downstream_model_id, provider_model_id, priority, weight, max_concurrency, status)
VALUES ('00000000-0000-0000-0000-00000000b040', '00000000-0000-0000-0000-00000000b021', '00000000-0000-0000-0000-00000000b011', 0, 100, NULL, 'active')
ON CONFLICT (downstream_model_id, provider_model_id) DO UPDATE SET max_concurrency = NULL, status = 'active';
EOF
```

### 5.2 触发 Flyway 迁移并导入 Seed

短暂启动 `WorkerApplication`（会自动执行 Postgres Flyway 迁移并初始化 ClickHouse 表），再导入 `seed.sql`：

```bash
cd "$REPO_DIR"
WK_CP=$(cat "$REPO_DIR/out/bench/cp/worker.full.cp")
java -Xms256m -Xmx512m -cp "$WK_CP" app.maltese.hyperllm.worker.WorkerApplication \
  > "$REPO_DIR/out/bench/init-worker.log" 2>&1 &
WK_INIT_PID=$!

for i in $(seq 1 45); do
  if grep -q "Started WorkerApplication" "$REPO_DIR/out/bench/init-worker.log" 2>/dev/null; then
    echo "Worker migration ready in ${i}s"
    break
  fi
  sleep 1
done

docker compose exec -T postgres psql -U hyperllm -d hyperllm -v ON_ERROR_STOP=1 < "$REPO_DIR/out/bench/seed.sql"

# 验证数据写入
docker compose exec -T postgres psql -U hyperllm -d hyperllm -c \
  "SELECT d.name, r.max_concurrency, p.base_url, pm.protocol, w.balance
   FROM downstream_model d
   JOIN route r ON r.downstream_model_id = d.id
   JOIN provider_model pm ON pm.id = r.provider_model_id
   JOIN provider p ON p.id = pm.provider_id
   CROSS JOIN wallet w;"

kill "$WK_INIT_PID" 2>/dev/null || true
wait "$WK_INIT_PID" 2>/dev/null || true
```

---

## 6. 一键执行 4C8G 压测脚本（root）

### 6.1 创建主压测脚本 `out/bench/run_4c8g_root.sh`

该脚本支持通过环境变量灵活切换：
- `BENCH_OUT_NAME`：本轮输出目录名（默认 `run1`）
- `BENCH_STAGES`：阶梯格式 `"并发:ramp秒:warmup秒:持续秒 ..."`（默认 `1000:15:15:45 1500:15:15:45 2000:20:15:45`）
- `HYPERLLM_ARCHIVE_ENABLED`：是否开启归档（默认 `true`）
- `JVM_GC_OPTS`：GC 参数（默认 G1GC `-XX:+UseG1GC -XX:MaxGCPauseMillis=100`，也可直接切为分代 ZGC `-XX:+UseZGC`）
- `JVM_XMS` / `JVM_XMX`：堆大小（默认 `4g`）

```bash
cat > "$REPO_DIR/out/bench/run_4c8g_root.sh" <<'EOF'
#!/usr/bin/env bash
set -euo pipefail

ROOT="${REPO_DIR:-/opt/HyperLLM}"
NVME="${NVME_DIR:-/data/hyperllm-bench}"
OUT_NAME="${BENCH_OUT_NAME:-run1}"
OUT="$ROOT/out/bench/$OUT_NAME"
BIN="$ROOT/out/bench/bin"
CP_DIR="$ROOT/out/bench/cp"
PROF="$OUT/profiles"
ASPROF="${ASPROF_BIN:-/opt/async-profiler/bin/asprof}"
API_KEY="sk-bench000000000000000000000000000000000000000000000001"

ARCHIVE_ENABLED="${HYPERLLM_ARCHIVE_ENABLED:-true}"
JVM_XMS="${JVM_XMS:-4g}"
JVM_XMX="${JVM_XMX:-4g}"
JVM_GC_OPTS="${JVM_GC_OPTS:--XX:+UseG1GC -XX:MaxGCPauseMillis=100}"

LAST_CORE=$(($(nproc) - 1))
OTHER_CORES="${OTHER_CORES:-4-${LAST_CORE}}"
GW_CORES="${GW_CORES:-0-3}"
UNIT="hyperllm-bench-gw.scope"

cd "$ROOT"
ulimit -n 1048576 || ulimit -n 65535
mkdir -p "$PROF" "$NVME/gateway-spool-$OUT_NAME" "$NVME/gateway-wal-$OUT_NAME"
rm -f "$PROF"/gc.log "$PROF"/gateway_oom.hprof "$PROF"/*.jfr "$PROF"/*.html "$OUT"/*.log

GW_CP=$(cat "$CP_DIR/gateway.full.cp")
WK_CP=$(cat "$CP_DIR/worker.full.cp")

PIDS=()
cleanup() {
  for p in "${PIDS[@]:-}"; do
    kill "$p" 2>/dev/null || true
  done
  systemctl stop "$UNIT" 2>/dev/null || true
}
trap cleanup EXIT

echo "=== [1/6] Reset wallet to USD 100,000,000 & flush Redis ==="
docker compose exec -T postgres psql -U hyperllm -d hyperllm \
  -c "UPDATE wallet SET balance = 100000000.00000000 WHERE id = '00000000-0000-0000-0000-00000000b002';"
docker compose exec -T redis redis-cli FLUSHDB

echo "=== [2/6] Start Mock Upstream (io_uring) on cores ${OTHER_CORES} ==="
taskset -c "$OTHER_CORES" "$BIN/upstream" \
  -listen 127.0.0.1:9090 \
  -shards 4 \
  -input-tokens 100000 \
  -output-tokens 1000 \
  -tokens-per-frame 5 \
  -tokens-per-second 200 \
  -report-interval 10s \
  > "$OUT/upstream.log" 2>&1 &
PIDS+=("$!")

echo "=== [3/6] Start Worker on cores ${OTHER_CORES} ==="
taskset -c "$OTHER_CORES" java -Xms256m -Xmx1g -cp "$WK_CP" \
  app.maltese.hyperllm.worker.WorkerApplication \
  > "$OUT/worker.log" 2>&1 &
PIDS+=("$!")

sleep 2
echo "=== [4/6] Start Gateway pinned to 4C8G (cores=${GW_CORES} HEAP=${JVM_XMS}/${JVM_XMX} GC='${JVM_GC_OPTS}' ARCHIVE=${ARCHIVE_ENABLED}) ==="
systemctl stop "$UNIT" 2>/dev/null || true
# shellcheck disable=SC2086
systemd-run --scope --unit="$UNIT" \
  -p CPUQuota=400% \
  -p MemoryMax=8G \
  -p MemorySwapMax=0 \
  -- taskset -c "$GW_CORES" env \
    HYPERLLM_UPSTREAM_MAX_CONNECTIONS=4096 \
    HYPERLLM_UPSTREAM_PENDING_ACQUIRE_TIMEOUT=10s \
    HYPERLLM_ARCHIVE_ENABLED="$ARCHIVE_ENABLED" \
    HYPERLLM_ARCHIVE_SPOOL_DIR="$NVME/gateway-spool-$OUT_NAME" \
    java \
      -XX:ActiveProcessorCount=4 \
      -Xms"$JVM_XMS" -Xmx"$JVM_XMX" \
      -XX:MaxDirectMemorySize=1536m \
      $JVM_GC_OPTS \
      -XX:+UnlockDiagnosticVMOptions \
      -XX:+DebugNonSafepoints \
      -XX:NativeMemoryTracking=summary \
      -XX:+HeapDumpOnOutOfMemoryError \
      -XX:HeapDumpPath="$PROF/gateway_oom.hprof" \
      -Xlog:gc*:file="$PROF/gc.log":time,uptime,level,tags \
      -Dhyperllm.gateway.billing-wal-path="$NVME/gateway-wal-$OUT_NAME/billing.wal" \
      -cp "$GW_CP" \
      app.maltese.hyperllm.gateway.GatewayApplication \
  > "$OUT/gateway.log" 2>&1 &
PIDS+=("$!")

GW_PID=""
for i in $(seq 1 45); do
  if grep -q "Started GatewayApplication" "$OUT/gateway.log" 2>/dev/null; then
    GW_PID=$(pgrep -f "app.maltese.hyperllm.gateway.GatewayApplication" | head -n 1 || true)
    echo "Gateway started in ${i}s (PID=$GW_PID)"
    break
  fi
  sleep 1
done

if [ -z "$GW_PID" ] || ! kill -0 "$GW_PID" 2>/dev/null; then
  echo "ERROR: Gateway failed to start!"
  tail -n 60 "$OUT/gateway.log"
  exit 1
fi

CGROUP_REL=$(awk -F: '$1=="0"{print $3}' /proc/"$GW_PID"/cgroup)
CGROUP_DIR="/sys/fs/cgroup${CGROUP_REL}"
echo "Gateway cpus_allowed: $(grep Cpus_allowed_list /proc/"$GW_PID"/status)"
grep -E "io_uring|simulated upstream listening" "$OUT/upstream.log" || true

# 后台每 2s 记录 RSS / cgroup 内存 / OOM / FD / 线程数
(
  echo "ts,alive,rss_mb,cgroup_mem_mb,cgroup_peak_mb,oom_kill,fds,threads" > "$OUT/monitor.log"
  while kill -0 "$GW_PID" 2>/dev/null; do
    ts=$(date +%H:%M:%S)
    rss_kb=$(awk '/VmRSS:/{print $2}' /proc/"$GW_PID"/status 2>/dev/null || echo 0)
    threads=$(awk '/Threads:/{print $2}' /proc/"$GW_PID"/status 2>/dev/null || echo 0)
    fds=$(ls /proc/"$GW_PID"/fd 2>/dev/null | wc -l || echo 0)
    cg_cur=$(cat "$CGROUP_DIR/memory.current" 2>/dev/null || echo 0)
    cg_peak=$(cat "$CGROUP_DIR/memory.peak" 2>/dev/null || echo 0)
    oom_k=$(awk '/^oom_kill /{print $2}' "$CGROUP_DIR/memory.events" 2>/dev/null || echo 0)
    awk -v ts="$ts" -v r="$rss_kb" -v c="$cg_cur" -v p="$cg_peak" -v o="$oom_k" -v f="$fds" -v t="$threads" \
      'BEGIN { printf "%s,1,%.1f,%.1f,%.1f,%d,%d,%d\n", ts, r/1024.0, c/1048576.0, p/1048576.0, o, f, t }' >> "$OUT/monitor.log"
    sleep 2
  done
) &
PIDS+=("$!")

check_gw_alive() {
  if ! kill -0 "$GW_PID" 2>/dev/null; then
    echo "!!! GATEWAY PROCESS DIED (PID=$GW_PID) !!!"
    cat "$CGROUP_DIR/memory.events" 2>/dev/null || true
    tail -n 50 "$OUT/gateway.log"
    return 1
  fi
}

echo ""
echo "=== [5/6] SMOKE CHECK (c=4, 8s) & JIT WARMUP (c=200, 60s) ==="
taskset -c "$OTHER_CORES" "$BIN/load" \
  -url http://127.0.0.1:8080/v1/messages \
  -api-key "$API_KEY" \
  -model benchmark \
  -concurrency 4 \
  -input-tokens 100000 \
  -output-tokens 1000 \
  -ramp 1s -warmup 0s -duration 8s -drain 10s -report-interval 5s \
  2>&1 | tee "$OUT/load_smoke.log"

if ! grep -q "final .*completed=[1-9]" "$OUT/load_smoke.log" || ! grep -q "failed=0" "$OUT/load_smoke.log"; then
  echo "ERROR: Smoke test failed! Aborting."
  tail -n 40 "$OUT/gateway.log"
  exit 1
fi

taskset -c "$OTHER_CORES" "$BIN/load" \
  -url http://127.0.0.1:8080/v1/messages \
  -api-key "$API_KEY" \
  -model benchmark \
  -concurrency 200 \
  -input-tokens 100000 \
  -output-tokens 1000 \
  -ramp 10s -warmup 0s -duration 60s -drain 15s -report-interval 15s \
  2>&1 | tee "$OUT/load_warmup.log"

check_gw_alive
sleep 5

run_stage() {
  local conc=$1 ramp=$2 warmup=$3 dur=$4
  echo ""
  echo "=== [6/6] STAGE c=$conc (ramp=${ramp}s warmup=${warmup}s dur=${dur}s) ==="
  check_gw_alive || return 1

  taskset -c "$OTHER_CORES" "$BIN/load" \
    -url http://127.0.0.1:8080/v1/messages \
    -api-key "$API_KEY" \
    -model benchmark \
    -concurrency "$conc" \
    -input-tokens 100000 \
    -output-tokens 1000 \
    -ramp "${ramp}s" -warmup "${warmup}s" -duration "${dur}s" -drain 20s -report-interval 10s \
    > "$OUT/load_c${conc}.log" 2>&1 &
  local ld_pid=$!

  local wait_s=$((ramp + warmup + 3))
  for _ in $(seq 1 "$wait_s"); do
    kill -0 "$GW_PID" 2>/dev/null || break
    kill -0 "$ld_pid" 2>/dev/null || break
    sleep 1
  done

  if kill -0 "$GW_PID" 2>/dev/null; then
    echo ">>> Profiling at c=$conc: JFR (40s) + asprof CPU (20s) + Alloc (15s) + pidstat (35s)"
    jcmd "$GW_PID" JFR.start name="bench_c${conc}" settings=profile duration=40s filename="$PROF/jfr_c${conc}.jfr" 2>&1 || true
    pidstat -u -r -w -p "$GW_PID" 5 7 > "$PROF/pidstat_c${conc}.log" 2>&1 &
    local ps_pid=$!
    "$ASPROF" -d 20 -e cpu -f "$PROF/cpu_c${conc}.html" "$GW_PID" 2>&1 || true
    if kill -0 "$GW_PID" 2>/dev/null; then
      "$ASPROF" -d 15 -e alloc -f "$PROF/alloc_c${conc}.html" "$GW_PID" 2>&1 || true
    fi
    wait "$ps_pid" 2>/dev/null || true
  fi

  wait "$ld_pid" || true
  cat "$OUT/load_c${conc}.log"
  grep -E "Average|平均时间" "$PROF/pidstat_c${conc}.log" 2>/dev/null | head -n 4 || true
  check_gw_alive || return 1
  jcmd "$GW_PID" GC.heap_info 2>&1 | head -n 6 || true
  sleep 5
}

STAGES="${BENCH_STAGES:-1000:15:15:45 1500:15:15:45 2000:20:15:45}"
for spec in $STAGES; do
  IFS=: read -r c r w d <<< "$spec"
  kill -0 "$GW_PID" 2>/dev/null && run_stage "$c" "$r" "$w" "$d" || true
done

echo ""
echo "=== RESOURCE SUMMARY (last 10 samples) ==="
tail -n 10 "$OUT/monitor.log"
echo "=== ERROR / OOM / ARCHIVE DROP CHECK ==="
grep -iE "OutOfMemoryError|OOM|ERROR|dropped=|Failed archiving|Failed publishing|Direct buffer" "$OUT/gateway.log" | tail -n 20 || echo "Clean: no errors"
echo "=== PROFILES ==="
ls -lh "$PROF"
EOF
chmod +x "$REPO_DIR/out/bench/run_4c8g_root.sh"
```

### 6.2 常用运行方式

```bash
# 1. 标准 4C8G + G1GC (-Xmx4g) + 开启归档（约 6 分钟）
BENCH_OUT_NAME=g1-4g \
BENCH_STAGES="1000:15:15:45 1500:15:15:45 2000:20:15:45" \
HYPERLLM_ARCHIVE_ENABLED=true \
JVM_XMS=4g JVM_XMX=4g \
JVM_GC_OPTS="-XX:+UseG1GC -XX:MaxGCPauseMillis=100" \
  bash "$REPO_DIR/out/bench/run_4c8g_root.sh"

# 2. 4C8G + 分代 ZGC (-Xmx5g) + 开启归档（需要 OpenJDK 25）
BENCH_OUT_NAME=zgc-5g \
BENCH_STAGES="1000:15:15:45 1500:15:15:45 2000:20:15:45" \
HYPERLLM_ARCHIVE_ENABLED=true \
JVM_XMS=5g JVM_XMX=5g \
JVM_GC_OPTS="-XX:+UseZGC" \
  bash "$REPO_DIR/out/bench/run_4c8g_root.sh"

# 3. 关闭归档作为纯转发对照
BENCH_OUT_NAME=no-archive \
HYPERLLM_ARCHIVE_ENABLED=false \
  bash "$REPO_DIR/out/bench/run_4c8g_root.sh"
```

### 6.3 关键参数速查

| 参数 | 作用与建议值 |
|---|---|
| `-XX:ActiveProcessorCount=4` | 确保 Reactor Netty epoll、Reactor `parallel` 与 G1/ZGC 线程数全部按 4 核计算，而非宿主机总核数 |
| `-p CPUQuota=400% -p MemoryMax=8G -p MemorySwapMax=0` | 内核 cgroup v2 硬限制 4 核 8G，禁止 Swap（真实暴露 OOM 边界） |
| `HYPERLLM_UPSTREAM_MAX_CONNECTIONS=4096` | 上游连接池上限，**必须大于目标最大并发流数**（默认 512 会在 >512 并发时排队超时） |
| `-XX:MaxDirectMemorySize=1536m` | 限制 Netty 堆外直接内存上限，防止堆外内存无限膨胀触发 cgroup OOM |
| `HYPERLLM_ARCHIVE_SPOOL_DIR` | 指向 NVMe 分区目录，避免写入 `/tmp` tmpfs |
| `billing-wal-path` | 指向 NVMe 分区目录，存储 Kafka 不可用时的本地 WAL |

### 6.4 扩展到双机独立压测（网关机 + 压测/中间件机分离）

若使用两台独立机器（网关机 `10.0.0.10`，压测/中间件机 `10.0.0.20`）：
1. 在 `10.0.0.20` 上启动 5 个中间件（修改 `docker-compose.yaml` 中 Kafka `KAFKA_ADVERTISED_LISTENERS` 的 `PLAINTEXT_HOST` 为 `10.0.0.20:29092`）、`worker` 与 `upstream -listen 0.0.0.0:9090`。
2. `seed.sql` 中 `provider.base_url` 改为 `http://10.0.0.20:9090`。
3. 网关机 `10.0.0.10` 的 `.env` / 环境变量指向 `10.0.0.20`（Postgres、Redis、Kafka、ClickHouse、RustFS），无需 `taskset` 拆核（整机就是 4C8G）。
4. 压测机 `10.0.0.20` 上运行 `load -url http://10.0.0.10:8080/v1/messages ...`。

---

## 7. 结果解读与深度剖析命令

### 7.1 Load Client 输出指标说明

```text
final active=0 peak=2000 started=15631 completed=15631 failed=0 \
  completed_per_second=347.36 agg_output_tps=347355.6 \
  response_headers_p50/p95/p99=485ms/1.14s/1.37s \
  first_content_p50/p95/p99=635ms/1.48s/1.76s \
  frame_gap_p50/p95/p99=2µs/179ms/461ms \
  decode_tps_p01/p05/p50=172.8/183.0/206.1 errors=[]
```

* **`first_content_p99`**：即 **TTFT p99**（发送请求到收到首个有效内容 SSE 帧），验收目标 `≤ 500ms`。
* **`response_headers_p99`**：网关完成鉴权 + 计费预扣 + 转发到上游并收到响应头的延迟。
* **`decode_tps_p01/p05/p50`**：单条流的实际输出速度（tok/s），越接近 `200` 说明流式背压越小。
* **`completed_per_second`**：实测 RPS（每条流持续 5s，理论最大 RPS ≈ `并发数 / 5`）。

### 7.2 GC 日志精确统计（避开 `[gc,start]` 双重计数）

```bash
python3 - "$REPO_DIR/out/bench/g1-4g/profiles/gc.log" <<'EOF'
import re, sys
text = open(sys.argv[1]).read()
young = [float(x) for x in re.findall(r"\[info\]\[gc\s+\] GC\(\d+\) Pause Young.*?(\d+\.\d+)ms", text)]
full  = [float(x) for x in re.findall(r"\[info\]\[gc\s+\] GC\(\d+\) Pause Full.*?(\d+\.\d+)ms", text)]
zgc   = [float(x) for x in re.findall(r"\[info\]\[gc\s+\] GC\(\d+\) (?:Major|Minor) Collection.*?(\d+\.\d+)ms", text)]
evac  = len(re.findall(r"Evacuation Failure|To-space exhausted|Allocation Stall", text))
heaps = [int(m) for m in re.findall(r"\d+M->(\d+)M\(\d+M\)", text)]
print(f"G1 Young: count={len(young)} avg={sum(young)/max(len(young),1):.1f}ms max={max(young,default=0):.1f}ms sum={sum(young)/1000:.2f}s")
print(f"G1 Full:  count={len(full)} | EvacFail/Stall: {evac} | Post-GC Heap Max: {max(heaps,default=0)}M")
if zgc:
    print(f"ZGC cycles: {len(zgc)} avg={sum(zgc)/len(zgc):.1f}ms max={max(zgc):.1f}ms")
EOF
```

### 7.3 JFR CPU 与内存分配热点统计

```bash
# 按线程组与叶函数统计 CPU 样本
python3 - "$REPO_DIR/out/bench/g1-4g/profiles/jfr_c2000.jfr" <<'EOF'
import subprocess, re, sys
from collections import Counter

out = subprocess.check_output(["jfr", "print", "--events", "jdk.ExecutionSample", sys.argv[1]], text=True)
threads, leaves = Counter(), Counter()
total = 0
for b in out.split("jdk.ExecutionSample {")[1:]:
    total += 1
    m = re.search(r'sampledThread = "([^"]+)"', b)
    threads[re.sub(r"-\d+$", "-*", m.group(1) if m else "unknown")] += 1
    frames = re.findall(r"^\s+([a-zA-Z0-9_.$<>]+\([^)]*\))", b, re.M)
    if frames:
        leaves[frames[0]] += 1

print(f"Total CPU samples: {total}")
print("--- By Thread Group ---")
for k, v in threads.most_common(10):
    print(f"  {v*100/total:5.1f}% ({v:5d})  {k}")
print("--- Top Leaf Methods ---")
for k, v in leaves.most_common(15):
    print(f"  {v*100/total:5.1f}% ({v:5d})  {k}")
EOF

# 统计内存分配热点（jdk.ObjectAllocationSample）
python3 - "$REPO_DIR/out/bench/g1-4g/profiles/jfr_c2000.jfr" <<'EOF'
import subprocess, re, sys
from collections import Counter

out = subprocess.check_output(["jfr", "print", "--events", "jdk.ObjectAllocationSample", sys.argv[1]], text=True)
threads, stacks = Counter(), Counter()
total = 0
for b in out.split("jdk.ObjectAllocationSample {")[1:]:
    mw = re.search(r"weight = (\d+)", b)
    w = int(mw.group(1)) if mw else 0
    total += w
    mt = re.search(r'eventThread = "([^"]+)"', b)
    threads[re.sub(r"-\d+$", "-*", mt.group(1) if mt else "unknown")] += w
    frames = re.findall(r"^\s+([a-zA-Z0-9_.$<>]+\([^)]*\))", b, re.M)
    stacks[" / ".join(frames[:3])] += w

print(f"Total sampled alloc weight: {total/1e6:.2f} MB")
for k, v in threads.most_common(6):
    print(f"  {v*100/max(total,1):5.1f}%  {k}")
print("--- Top Alloc Stacks ---")
for k, v in stacks.most_common(12):
    print(f"  {v*100/max(total,1):5.1f}%  {k}")
EOF
```

浏览器直接打开 `out/bench/<OUT_NAME>/profiles/cpu_c*.html` 和 `alloc_c*.html` 即可交互式查看完整 CPU 与内存分配火焰图。

---

## 8. 常见问题排障清单

| 现象 | 常见原因 | 解决方法 |
|---|---|---|
| `Too many open files` | shell 或 systemd 未继承高 `nofile` | 检查 `ulimit -n` 与 `/etc/systemd/system.conf.d/99-nofile.conf` 并 `systemctl daemon-reexec` |
| `Cannot assign requested address` | 本机临时端口耗尽或 `TIME_WAIT` 堆积 | 确认已应用第 2.1 节 `ip_local_port_range` 与 `tcp_tw_reuse=1` |
| 上游报 `PendingAcquireTimeoutException` | `HYPERLLM_UPSTREAM_MAX_CONNECTIONS` 小于并发数 | 确保设为 `>= 4096`（高于最大并发流数） |
| 返回 `413 Payload Too Large` | 请求体超过 `max-in-memory-size`（默认 2MB） | 确认单请求字节数 ≤ 2MB，或调整 `spring.http.codecs.max-in-memory-size` |
| 压测中途大量 `402` / 余额不足 | 上一轮压测耗尽钱包或 Redis 缓存残留 | 每轮压测前务必重置 Postgres `wallet.balance` 并执行 `redis-cli FLUSHDB` |
| `async-profiler` 报错 `perf_event_open failed` | `perf_event_paranoid > 1` 或容器内核受限 | 执行 `sysctl -w kernel.perf_event_paranoid=-1 kernel.kptr_restrict=0`；若云服务器禁止硬件 PMU，可改用 `asprof -e itimer` |
| Mock Upstream 日志未显示 `sender=io_uring` | 内核 < 5.10 或 seccomp 禁用 `io_uring` | 升级内核或放开 `io_uring` 系统调用；会自动回退 `epoll`，但高并发下建议开启 `io_uring` |
| 归档报错 `No space left on device` | `HYPERLLM_ARCHIVE_SPOOL_DIR` 落在了小容量 `/tmp` | 确认指向真实 NVMe 分区目录，并定期清理旧压测目录 `$NVME_DIR/gateway-spool-*` |
| Gateway 进程突然消失且日志无异常 | 触碰 cgroup `MemoryMax=8G` 被内核 OOM Killer 杀死 | 查看 `monitor.log` 的 `oom_kill` 列和 `dmesg -T \| grep -i oom`，适当调低 `-Xmx` 或 `MaxDirectMemorySize` |
