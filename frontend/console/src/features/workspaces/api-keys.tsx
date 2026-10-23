import { useState, type FormEvent } from 'react'
import { useMutation, useQuery, useQueryClient } from '@tanstack/react-query'
import { Button } from '@/components/ui/button'
import { Input } from '@/components/ui/input'
import { Dialog, DialogContent, DialogDescription, DialogHeader, DialogTitle } from '@/components/ui/dialog'
import { CopyButton } from '@/components/common/copy-button'
import { EmptyState } from '@/components/common/empty-state'
import { ErrorState } from '@/components/common/error-state'
import { notifyError } from '@/lib/notify'
import { createApiKey, listApiKeys, revokeApiKey } from '@/lib/api/endpoints'
import type { ApiKey } from '@/lib/api/types'
import { formatDateTime } from '@/lib/format'

export function ApiKeys({ projectId }: { projectId: string }) {
  const client = useQueryClient()
  const query = useQuery({ queryKey: ['api-keys', projectId], queryFn: () => listApiKeys(projectId) })
  const [creating, setCreating] = useState(false)
  const [name, setName] = useState('')
  const [expiresAt, setExpiresAt] = useState('')
  const [plaintext, setPlaintext] = useState<string | null>(null)
  const [revoking, setRevoking] = useState<ApiKey | null>(null)
  const create = useMutation({ mutationFn: () => createApiKey(projectId, { name: name.trim(), expiresAt: expiresAt ? new Date(expiresAt).toISOString() : null }), onSuccess: (data) => { setPlaintext(data.plaintext); void client.invalidateQueries({ queryKey: ['api-keys', projectId] }) }, onError: (error) => notifyError('创建失败', error) })
  const revoke = useMutation({ mutationFn: revokeApiKey, onSuccess: () => { setRevoking(null); void client.invalidateQueries({ queryKey: ['api-keys', projectId] }) }, onError: (error) => notifyError('撤销失败', error) })
  function submit(event: FormEvent) { event.preventDefault(); create.mutate() }
  function closeCreation() { setCreating(false); setPlaintext(null); setName(''); setExpiresAt(''); create.reset() }
  return <section className="space-y-4 border-t pt-6"><div className="flex justify-between"><h3 className="text-lg font-semibold">API 密钥</h3><Button onClick={() => setCreating(true)}>创建密钥</Button></div>
    {query.isPending ? <p>加载中…</p> : query.error ? <ErrorState error={query.error} onRetry={() => void query.refetch()} /> : query.data.length === 0 ? <EmptyState title="暂无 API 密钥" /> : <div className="overflow-x-auto rounded-lg border"><table className="w-full text-left text-sm"><thead className="bg-muted"><tr><th className="p-3">名称</th><th className="p-3">前缀</th><th className="p-3">状态</th><th className="p-3">到期时间</th><th className="p-3">最近使用</th><th className="p-3"><span className="sr-only">操作</span></th></tr></thead><tbody>{query.data.map((key) => <tr className="border-t" key={key.id}><td className="p-3">{key.name}</td><td className="p-3 font-mono">{key.keyPrefix}</td><td className="p-3">{key.status === 'active' ? '启用' : key.status === 'revoked' ? '已撤销' : key.status}</td><td className="p-3">{formatDateTime(key.expiresAt)}</td><td className="p-3">{formatDateTime(key.lastUsedAt)}</td><td className="p-3 text-right">{key.status !== 'revoked' && <Button variant="outline" size="sm" onClick={() => { revoke.reset(); setRevoking(key) }}>撤销</Button>}</td></tr>)}</tbody></table></div>}
    <Dialog open={creating} onOpenChange={(open) => { if (!open && !plaintext && !create.isPending) closeCreation() }}><DialogContent showCloseButton={!plaintext}><DialogHeader><DialogTitle>{plaintext ? '保存密钥' : '创建 API 密钥'}</DialogTitle><DialogDescription className={plaintext ? undefined : "sr-only"}>{plaintext ? '密钥只显示这一次，请立即保存。' : '填写密钥信息。'}</DialogDescription></DialogHeader>
      {plaintext ? <div className="space-y-4"><div className="break-all rounded-md border bg-muted p-3 font-mono text-sm">{plaintext}</div><CopyButton value={plaintext} label="复制密钥" size="sm" /><div><Button onClick={closeCreation}>我已保存</Button></div></div> : <form className="space-y-4" onSubmit={submit}><div className="space-y-2"><label htmlFor="key-name">名称</label><Input id="key-name" value={name} onChange={(event) => setName(event.target.value)} required maxLength={120} /></div><div className="space-y-2"><label htmlFor="key-expiry">到期时间（本地时间，可选）</label><Input id="key-expiry" type="datetime-local" value={expiresAt} onChange={(event) => setExpiresAt(event.target.value)} /></div><Button disabled={create.isPending || !name.trim()}>{create.isPending ? '创建中…' : '创建'}</Button></form>}
    </DialogContent></Dialog>
    <Dialog open={revoking !== null} onOpenChange={(open) => { if (!open && !revoke.isPending) setRevoking(null) }}><DialogContent><DialogHeader><DialogTitle>撤销 API 密钥</DialogTitle><DialogDescription>确认撤销 {revoking?.name}？使用该密钥的请求将无法通过认证。</DialogDescription></DialogHeader><div><Button variant="destructive" disabled={revoke.isPending} onClick={() => revoking && revoke.mutate(revoking.id)}>{revoke.isPending ? '撤销中…' : '确认撤销'}</Button></div></DialogContent></Dialog>
  </section>
}
