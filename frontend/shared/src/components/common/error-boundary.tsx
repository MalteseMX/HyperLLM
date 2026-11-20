import { Component, type ErrorInfo, type ReactNode } from 'react'
import { AlertTriangle, RotateCcw } from 'lucide-react'
import { Button } from '../ui/button'

interface ErrorBoundaryState {
  error: Error | null
}

export class ErrorBoundary extends Component<{ children: ReactNode }, ErrorBoundaryState> {
  state: ErrorBoundaryState = { error: null }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { error }
  }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Unhandled UI render error:', error, info)
  }

  render() {
    if (!this.state.error) {
      return this.props.children
    }
    return (
      <div className="flex min-h-[60dvh] items-center justify-center p-6">
        <div className="apple-surface w-full max-w-md space-y-4 rounded-[22px] p-7 text-center">
          <div className="mx-auto flex size-12 items-center justify-center rounded-full bg-(--status-danger-bg) text-(--status-danger-fg)">
            <AlertTriangle className="size-6" strokeWidth={1.75} />
          </div>
          <div className="space-y-1">
            <h1 className="text-lg font-semibold text-foreground">界面渲染遇到意外错误</h1>
            <p className="text-xs leading-relaxed text-muted-foreground">
              {this.state.error.message || '请尝试重新加载当前视图。'}
            </p>
          </div>
          <Button
            type="button"
            onClick={() => {
              this.setState({ error: null })
              window.location.reload()
            }}
          >
            <RotateCcw className="size-4" strokeWidth={1.75} />
            重新加载
          </Button>
        </div>
      </div>
    )
  }
}
