import { Component, type ErrorInfo, type ReactNode } from 'react'

export class ErrorBoundary extends Component<{ children: ReactNode; resetKey: string }, { error?: Error }> {
  state: { error?: Error } = {}

  static getDerivedStateFromError(error: Error) { return { error } }

  componentDidCatch(error: Error, info: ErrorInfo) {
    console.error('Dashboard view failed to render', error, info.componentStack)
  }

  componentDidUpdate(previous: { resetKey: string }) {
    if (previous.resetKey !== this.props.resetKey && this.state.error) this.setState({ error: undefined })
  }

  render() {
    if (this.state.error) return <section className="error-boundary" role="alert"><p className="kicker">Visualization render failure</p><h1>This view could not be rendered</h1><p>{this.state.error.message}</p><button className="secondary" onClick={() => this.setState({ error: undefined })}>Retry view</button></section>
    return this.props.children
  }
}
