import { Component, type ErrorInfo, type ReactNode } from 'react'
import { useLocation } from 'react-router-dom'
import { Alert, AlertTitle, Button } from '@mui/material'

interface Props {
  children: ReactNode
  // While an error is shown, a change of this key clears it (e.g. the user navigated away).
  resetKey?: string
}

interface State {
  error: unknown
  hasError: boolean
  errorKey?: string
}

export class ErrorBoundary extends Component<Props, State> {
  state: State = { error: undefined, hasError: false }

  static getDerivedStateFromError(error: unknown): Partial<State> {
    return { error, hasError: true, errorKey: undefined }
  }

  // Runs after getDerivedStateFromError: remember the key the error belongs to, and clear the
  // error once the key moves on. The children are not remounted on key changes otherwise.
  static getDerivedStateFromProps(props: Props, state: State): Partial<State> | null {
    if (!state.hasError) return null
    if (state.errorKey === undefined) return { errorKey: props.resetKey ?? '' }
    if ((props.resetKey ?? '') !== state.errorKey) return { error: undefined, hasError: false, errorKey: undefined }
    return null
  }

  componentDidCatch(error: unknown, info: ErrorInfo) {
    console.error('Render error', error, info.componentStack)
  }

  reset = () => this.setState({ error: undefined, hasError: false, errorKey: undefined })

  render() {
    if (!this.state.hasError) return this.props.children
    const message = this.state.error instanceof Error ? this.state.error.message : String(this.state.error)
    return (
      <Alert
        severity="error"
        role="alert"
        action={
          <Button color="inherit" size="small" onClick={this.reset}>
            Try again
          </Button>
        }
      >
        <AlertTitle>This page failed to render</AlertTitle>
        {message}
      </Alert>
    )
  }
}

// RouteErrorBoundary clears its error when the route path changes.
export function RouteErrorBoundary({ children }: { children: ReactNode }) {
  const { pathname } = useLocation()
  return <ErrorBoundary resetKey={pathname}>{children}</ErrorBoundary>
}
