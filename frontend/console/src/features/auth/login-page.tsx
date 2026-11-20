import { useNavigate } from 'react-router'
import { toast } from 'sonner'
import { LoginView } from '@hyperllm/shared'

export function LoginPage() {
  const navigate = useNavigate()

  return (
    <LoginView
      title="HyperLLM 开发者控制台"
      subtitle="管理工作区、项目 API Key、模型能力目录与脱敏调用日志"
      logoLabel="H"
      accentClassName="bg-[#007aff]"
      onSuccess={() => {
        toast.success('已登录开发者控制台')
        void navigate('/overview', { replace: true })
      }}
    />
  )
}
