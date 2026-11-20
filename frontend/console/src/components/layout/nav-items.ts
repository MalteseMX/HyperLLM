import type { NavItemConfig } from '@hyperllm/shared'
import { KeyRound, LayoutDashboard, ScrollText, Sparkles, Users } from 'lucide-react'

export const CONSOLE_NAV_GROUPS = ['工作台']

export const CONSOLE_NAV_ITEMS: NavItemConfig[] = [
  {
    path: '/overview',
    label: '概览与钱包',
    group: '工作台',
    keywords: ['overview', 'wallet', 'balance', 'workspace', '概览', '钱包', '余额', 'zdr'],
    icon: LayoutDashboard,
  },
  {
    path: '/projects',
    label: '项目与 API Key',
    group: '工作台',
    keywords: ['projects', 'api key', 'secret', 'revoke', '项目', '密钥', '令牌'],
    icon: KeyRound,
  },
  {
    path: '/request-logs',
    label: '请求日志',
    group: '工作台',
    keywords: ['logs', 'telemetry', 'tokens', 'latency', '日志', '调用记录'],
    icon: ScrollText,
  },
  {
    path: '/models',
    label: '可用模型',
    group: '工作台',
    keywords: ['models', 'capabilities', 'tools', 'thinking', '模型', '能力'],
    icon: Sparkles,
  },
  {
    path: '/members',
    label: '成员管理',
    group: '工作台',
    keywords: ['members', 'invite', 'role', 'owner', '成员', '邀请', '权限'],
    icon: Users,
  },
]
