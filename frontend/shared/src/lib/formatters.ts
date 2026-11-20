export type SemanticTone = 'default' | 'secondary' | 'destructive' | 'outline' | 'success' | 'warning'

export interface LabelMeta {
  label: string
  tone: SemanticTone
}

export function middleTruncate(value: string | null | undefined, head = 8, tail = 6): string {
  if (!value) {
    return '—'
  }
  if (value.length <= head + tail + 1) {
    return value
  }
  return `${value.slice(0, head)}…${value.slice(-tail)}`
}

const ADMIN_ROLE_MAP: Record<string, LabelMeta> = {
  super_admin: { label: '超级管理员', tone: 'default' },
  admin: { label: '平台管理员', tone: 'secondary' },
}

const ACCOUNT_STATUS_MAP: Record<string, LabelMeta> = {
  active: { label: '正常', tone: 'success' },
  suspended: { label: '已停用', tone: 'warning' },
  closed: { label: '已关闭', tone: 'destructive' },
}

const WORKSPACE_STATUS_MAP: Record<string, LabelMeta> = {
  active: { label: '正常', tone: 'success' },
  suspended: { label: '已暂停', tone: 'warning' },
  closed: { label: '已关闭', tone: 'destructive' },
}

const MEMBER_ROLE_MAP: Record<string, LabelMeta> = {
  owner: { label: '所有者', tone: 'default' },
  admin: { label: '管理员', tone: 'secondary' },
  member: { label: '成员', tone: 'outline' },
}

const PROJECT_STATUS_MAP: Record<string, LabelMeta> = {
  active: { label: '正常', tone: 'success' },
  archived: { label: '已归档', tone: 'outline' },
}

const API_KEY_STATUS_MAP: Record<string, LabelMeta> = {
  active: { label: '生效中', tone: 'success' },
  revoked: { label: '已吊销', tone: 'destructive' },
}

const CATALOG_STATUS_MAP: Record<string, LabelMeta> = {
  active: { label: '启用', tone: 'success' },
  disabled: { label: '已停用', tone: 'warning' },
  archived: { label: '已归档', tone: 'outline' },
}

const WALLET_STATUS_MAP: Record<string, LabelMeta> = {
  active: { label: '正常', tone: 'success' },
  suspended: { label: '已冻结', tone: 'warning' },
  closed: { label: '已关闭', tone: 'destructive' },
}

const ROUTING_STRATEGY_MAP: Record<string, string> = {
  priority_weighted: '优先级加权 (priority_weighted)',
  least_inflight: '最小在途负载 (least_inflight)',
  least_latency: '最低延迟 EWMA (least_latency)',
  cost_first: '渠道成本优先 (cost_first)',
  sticky_cache: '前缀缓存粘性 (sticky_cache)',
}

const PROTOCOL_MAP: Record<string, LabelMeta> = {
  openai_chat: { label: 'OpenAI Chat', tone: 'secondary' },
  openai_responses: { label: 'OpenAI Responses', tone: 'default' },
  anthropic_messages: { label: 'Anthropic Messages', tone: 'secondary' },
}

const OUTCOME_MAP: Record<string, LabelMeta> = {
  success: { label: '成功', tone: 'success' },
  error: { label: '失败', tone: 'destructive' },
  timeout: { label: '超时', tone: 'warning' },
  canceled: { label: '已取消', tone: 'outline' },
}

const RETENTION_TIER_MAP: Record<string, LabelMeta> = {
  standard: { label: '标准 · 90 天', tone: 'secondary' },
  zdr: { label: 'ZDR · 7 天', tone: 'default' },
  zdr_flagged: { label: 'ZDR 风控 · 30 天', tone: 'warning' },
}

const AUDIT_ACTION_MAP: Record<string, LabelMeta> = {
  create: { label: '创建', tone: 'success' },
  update: { label: '变更', tone: 'default' },
  delete: { label: '删除', tone: 'destructive' },
  revoke: { label: '吊销', tone: 'destructive' },
  rotate: { label: '轮换凭据', tone: 'warning' },
  adjust: { label: '人工调账', tone: 'warning' },
  view_payload: { label: '查阅原文', tone: 'default' },
}

export function formatAdminRole(role: string): LabelMeta {
  return ADMIN_ROLE_MAP[role] ?? { label: role || '未知', tone: 'outline' }
}

export function formatAccountStatus(status: string): LabelMeta {
  return ACCOUNT_STATUS_MAP[status] ?? { label: status || '未知', tone: 'outline' }
}

export function formatWorkspaceStatus(status: string): LabelMeta {
  return WORKSPACE_STATUS_MAP[status] ?? { label: status || '未知', tone: 'outline' }
}

export function formatMemberRole(role: string): LabelMeta {
  return MEMBER_ROLE_MAP[role] ?? { label: role || '未知', tone: 'outline' }
}

export function formatProjectStatus(status: string): LabelMeta {
  return PROJECT_STATUS_MAP[status] ?? { label: status || '未知', tone: 'outline' }
}

export function formatAPIKeyStatus(status: string): LabelMeta {
  return API_KEY_STATUS_MAP[status] ?? { label: status || '未知', tone: 'outline' }
}

export function formatCatalogStatus(status: string): LabelMeta {
  return CATALOG_STATUS_MAP[status] ?? { label: status || '未知', tone: 'outline' }
}

export function formatWalletStatus(status: string): LabelMeta {
  return WALLET_STATUS_MAP[status] ?? { label: status || '未知', tone: 'outline' }
}

export function formatRoutingStrategy(strategy: string): string {
  return ROUTING_STRATEGY_MAP[strategy] ?? strategy
}

export function formatProtocol(proto: string | null | undefined): LabelMeta {
  if (!proto) return { label: '—', tone: 'outline' }
  return PROTOCOL_MAP[proto] ?? { label: proto, tone: 'outline' }
}

export function formatRequestOutcome(outcome: string): LabelMeta {
  return OUTCOME_MAP[outcome] ?? { label: outcome || '未知', tone: 'outline' }
}

export function formatRetentionTier(tier: string): LabelMeta {
  return RETENTION_TIER_MAP[tier] ?? { label: tier || '未知', tone: 'outline' }
}

export function formatAuditAction(action: string): LabelMeta {
  return AUDIT_ACTION_MAP[action] ?? { label: action || '未知', tone: 'secondary' }
}

export interface CapabilityDescriptor {
  key: string
  label: string
  category: '基础' | '工具与推理' | '有状态' | '托管工具'
}

export const PROTOCOL_CAPABILITIES: CapabilityDescriptor[] = [
  { key: 'text', label: '文本输入/输出', category: '基础' },
  { key: 'image', label: '图像输入', category: '基础' },
  { key: 'file', label: '文件/文档输入', category: '基础' },
  { key: 'streaming', label: 'SSE 流式输出', category: '基础' },
  { key: 'usage', label: 'Token 用量回传', category: '基础' },
  { key: 'refusal', label: '结构化拒答块', category: '基础' },
  { key: 'developer_role', label: 'Developer 角色', category: '基础' },
  { key: 'tool_call', label: '函数工具调用', category: '工具与推理' },
  { key: 'tool_result', label: '工具结果回传', category: '工具与推理' },
  { key: 'parallel_tool_calls', label: '并行工具调用', category: '工具与推理' },
  { key: 'tool_choice_required', label: '强制指定工具', category: '工具与推理' },
  { key: 'thinking', label: '思考链与加密回放', category: '工具与推理' },
  { key: 'state_previous_response_id', label: 'Previous Response ID', category: '有状态' },
  { key: 'state_store', label: '服务端响应存储', category: '有状态' },
  { key: 'state_background', label: '后台异步执行', category: '有状态' },
  { key: 'hosted_web_search', label: '托管 Web Search', category: '托管工具' },
  { key: 'hosted_file_search', label: '托管 File Search', category: '托管工具' },
  { key: 'hosted_computer_use', label: '托管 Computer Use', category: '托管工具' },
  { key: 'hosted_code_interpreter', label: '托管 Code Interpreter', category: '托管工具' },
]

export function listEnabledCapabilities(caps: Record<string, unknown> | null | undefined): string[] {
  if (!caps || typeof caps !== 'object') {
    return []
  }
  const enabled: string[] = []
  for (const [k, v] of Object.entries(caps)) {
    if (v === true) {
      enabled.push(k)
    }
  }
  return enabled
}

export function listDisabledCapabilities(caps: Record<string, unknown> | null | undefined): string[] {
  if (!caps || typeof caps !== 'object') {
    return []
  }
  const disabled: string[] = []
  for (const [k, v] of Object.entries(caps)) {
    if (v === false) {
      disabled.push(k)
    }
  }
  return disabled
}
