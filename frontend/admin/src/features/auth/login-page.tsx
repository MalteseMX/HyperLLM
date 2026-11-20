import { useNavigate } from 'react-router'
import { toast } from 'sonner'
import { LoginView } from '@hyperllm/shared'

export function LoginPage() {
  const navigate = useNavigate()

  return (
    <LoginView
      title="HyperLLM 运营控制面"
      subtitle="使用平台管理员账号登录目录、账务与审计中心"
      logoLabel="H"
      accentClassName="bg-[#564ade]"
      onSuccess={() => {
        toast.success('已登录运营控制面')
        void navigate('/workspaces', { replace: true })
      }}
    />
  )
}
