const STATUS_LABELS: Record<string, string> = {
  active: '启用',
  suspended: '已暂停',
  closed: '已关闭',
  disabled: '已禁用',
  archived: '已归档',
}

const PROTOCOL_LABELS: Record<string, string> = {
  openai_chat: 'OpenAI Chat',
  openai_responses: 'OpenAI Responses',
  anthropic_messages: 'Anthropic Messages',
}

const ROUTING_STRATEGY_LABELS: Record<string, string> = {
  priority_weighted: '优先级 + 权重',
  least_inflight: '最少并发',
  least_latency: '最低延迟',
  cost_first: '成本优先',
  sticky_cache: '缓存亲和',
}

const LEDGER_KIND_LABELS: Record<string, string> = {
  request: '调用计费',
  adjustment: '人工调整',
}

const DIRECTION_LABELS: Record<string, string> = {
  debit: '扣减',
  credit: '增加',
}

const USAGE_SOURCE_LABELS: Record<string, string> = {
  upstream: '上游返回',
  estimated: '估算',
}

const ROLE_LABELS: Record<string, string> = {
  owner: '所有者',
  admin: '管理员',
  member: '成员',
}

const ACTION_LABELS: Record<string, string> = {
  create: '创建',
  update: '更新',
  delete: '删除',
  adjust: '调整',
}

const ACTOR_TYPE_LABELS: Record<string, string> = {
  admin: '管理员',
  user: '用户',
  platform: '平台',
}

function label(labels: Record<string, string>, value: string | null | undefined): string {
  if (!value) {
    return '—'
  }
  return labels[value] ?? value
}

export const statusLabel = (value: string | null | undefined) =>
  label(STATUS_LABELS, value)
export const protocolLabel = (value: string | null | undefined) =>
  label(PROTOCOL_LABELS, value)
export const routingStrategyLabel = (value: string | null | undefined) =>
  label(ROUTING_STRATEGY_LABELS, value)
export const ledgerKindLabel = (value: string | null | undefined) =>
  label(LEDGER_KIND_LABELS, value)
export const directionLabel = (value: string | null | undefined) =>
  label(DIRECTION_LABELS, value)
export const usageSourceLabel = (value: string | null | undefined) =>
  label(USAGE_SOURCE_LABELS, value)
export const roleLabel = (value: string | null | undefined) =>
  label(ROLE_LABELS, value)
export const actionLabel = (value: string | null | undefined) =>
  label(ACTION_LABELS, value)
export const actorTypeLabel = (value: string | null | undefined) =>
  label(ACTOR_TYPE_LABELS, value)

export const PROTOCOLS = [
  { value: 'openai_chat', label: PROTOCOL_LABELS.openai_chat },
  { value: 'openai_responses', label: PROTOCOL_LABELS.openai_responses },
  { value: 'anthropic_messages', label: PROTOCOL_LABELS.anthropic_messages },
]

export const ROUTING_STRATEGIES = Object.entries(ROUTING_STRATEGY_LABELS).map(
  ([value, text]) => ({ value, label: text }),
)

export const WORKSPACE_STATUSES = [
  { value: 'active', label: STATUS_LABELS.active },
  { value: 'suspended', label: STATUS_LABELS.suspended },
  { value: 'closed', label: STATUS_LABELS.closed },
]

export const ACCOUNT_STATUSES = WORKSPACE_STATUSES

export const PROVIDER_STATUSES = [
  { value: 'active', label: STATUS_LABELS.active },
  { value: 'disabled', label: STATUS_LABELS.disabled },
]

export const PROJECT_STATUSES = [
  { value: 'active', label: STATUS_LABELS.active },
  { value: 'archived', label: STATUS_LABELS.archived },
]

export const CATALOG_STATUSES = PROVIDER_STATUSES

export const MEMBER_ROLES = [
  { value: 'owner', label: ROLE_LABELS.owner },
  { value: 'admin', label: ROLE_LABELS.admin },
  { value: 'member', label: ROLE_LABELS.member },
]
