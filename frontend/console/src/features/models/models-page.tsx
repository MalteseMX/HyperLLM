import { useState } from 'react'
import { useQuery } from '@tanstack/react-query'
import { Link, useParams } from 'react-router'
import { Input } from '@/components/ui/input'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { listModels } from '@/lib/api/endpoints'

export function ModelsPage() {
  const [search, setSearch] = useState('')
  const query = useQuery({ queryKey: ['models'], queryFn: listModels })
  const term = search.trim().toLowerCase()
  const models = query.data?.filter((model) => `${model.name} ${model.displayName ?? ''} ${model.modelGroup}`.toLowerCase().includes(term)) ?? []
  return <div className="space-y-5"><div><h1 className="text-2xl font-semibold">模型</h1></div><div className="max-w-sm"><label htmlFor="model-search" className="sr-only">搜索模型</label><Input id="model-search" placeholder="搜索模型名称或分组" value={search} onChange={(event) => setSearch(event.target.value)} /></div>
    {query.isPending ? <p>加载中…</p> : query.error ? <ErrorState error={query.error} onRetry={() => void query.refetch()} /> : models.length === 0 ? <EmptyState title={term ? '没有匹配的模型' : '暂无可用模型'} /> : <div className="divide-y rounded-lg border">{models.map((model) => <Link key={model.id} to={`/models/${model.id}`} className="block p-4 hover:bg-muted"><div className="font-medium">{model.displayName || model.name}</div><div className="text-sm text-muted-foreground">{model.name} · {model.modelGroup}</div></Link>)}</div>}
  </div>
}

export function ModelPage() {
  const { modelId = '' } = useParams()
  const query = useQuery({ queryKey: ['models'], queryFn: listModels })
  if (query.isPending) return <p>加载中…</p>
  if (query.error) return <ErrorState error={query.error} onRetry={() => void query.refetch()} />
  const model = query.data.find((item) => item.id === modelId)
  if (!model) return <EmptyState title="模型不存在或已不可用" action={<Link to="/models" className="text-sm underline">返回模型目录</Link>} />
  return <div className="space-y-5"><Link to="/models" className="text-sm text-muted-foreground hover:underline">返回模型目录</Link><h1 className="text-2xl font-semibold">{model.displayName || model.name}</h1><dl className="grid gap-4 text-sm sm:grid-cols-2"><div><dt className="text-muted-foreground">模型名称</dt><dd className="break-all font-mono">{model.name}</dd></div><div><dt className="text-muted-foreground">模型分组</dt><dd>{model.modelGroup}</dd></div><div><dt className="text-muted-foreground">状态</dt><dd>{model.status === 'active' ? '可用' : model.status}</dd></div></dl><section className="space-y-2"><h2 className="text-lg font-semibold">模型能力</h2>{Object.keys(model.capabilities ?? {}).length === 0 ? <p className="text-sm text-muted-foreground">暂无能力信息</p> : <dl className="divide-y rounded-lg border text-sm">{Object.entries(model.capabilities).map(([name, value]) => <div key={name} className="flex justify-between gap-4 p-3"><dt className="break-all">{name}</dt><dd className="break-all text-right text-muted-foreground">{typeof value === 'boolean' ? (value ? '支持' : '不支持') : typeof value === 'object' ? JSON.stringify(value) : String(value)}</dd></div>)}</dl>}</section></div>
}
