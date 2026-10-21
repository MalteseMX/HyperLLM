import { Link } from 'react-router'
import { EmptyState } from '@/components/common/empty-state'
import { Button } from '@/components/ui/button'

export function NotFoundPage() {
  return (
    <EmptyState
      title="页面不存在"
      description="地址可能已变更。"
      action={
        <Button render={<Link to="/" />} variant="outline">
          返回首页
        </Button>
      }
    />
  )
}
