import type { NavItemConfig } from '@hyperllm/shared'
import {
  Building2,
  Cpu,
  FileSearch,
  GitBranch,
  ScrollText,
  Users,
} from 'lucide-react'

export const ADMIN_NAV_GROUPS = ['租户与账务', '模型与路由', '观测与审计']

export const ADMIN_NAV_ITEMS: NavItemConfig[] = [
  {
    path: '/workspaces',
    label: '工作区与账务',
    group: '租户与账务',
    keywords: ['workspaces', 'projects', 'wallet', 'api key', 'zdr', '工作区', '项目', '钱包', '调账'],
    icon: Building2,
  },
  {
    path: '/accounts',
    label: '用户与管理员',
    group: '租户与账务',
    keywords: ['users', 'admins', 'super_admin', 'rbac', '用户', '管理员', '权限'],
    icon: Users,
  },
  {
    path: '/providers',
    label: '供应商与价格',
    group: '模型与路由',
    keywords: ['providers', 'credentials', 'provider_model', 'prices', '供应商', '凭据', '价格'],
    icon: Cpu,
  },
  {
    path: '/models',
    label: '模型组与路由',
    group: '模型与路由',
    keywords: ['model_groups', 'downstream', 'routes', 'priority', '模型组', '路由', '分桶'],
    icon: GitBranch,
  },
  {
    path: '/request-logs',
    label: '请求日志抽查',
    group: '观测与审计',
    keywords: ['request_logs', 'payload', 'zdr', 'clickhouse', '日志', '原文', '抽查'],
    icon: ScrollText,
  },
  {
    path: '/audit-logs',
    label: '安全审计',
    group: '观测与审计',
    keywords: ['audit', 'diff', '审计', '变更', '追溯'],
    icon: FileSearch,
  },
]
