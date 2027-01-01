import React from 'react';
import { AlertTriangle, RotateCcw, Home } from 'lucide-react';
import { Button } from './button';

export interface ErrorBoundaryProps {
  children: React.ReactNode;
  onReset?: () => void;
  onNavigateHome?: () => void;
  fallbackTitle?: string;
}

interface ErrorBoundaryState {
  hasError: boolean;
  error: Error | null;
}

export class ErrorBoundary extends React.Component<ErrorBoundaryProps, ErrorBoundaryState> {
  constructor(props: ErrorBoundaryProps) {
    super(props);
    this.state = { hasError: false, error: null };
  }

  static getDerivedStateFromError(error: Error): ErrorBoundaryState {
    return { hasError: true, error };
  }

  componentDidCatch(error: Error, info: React.ErrorInfo) {
    console.error('ErrorBoundary caught render error:', error, info.componentStack);
  }

  private handleRetry = () => {
    this.setState({ hasError: false, error: null });
    this.props.onReset?.();
  };

  private handleGoHome = () => {
    this.setState({ hasError: false, error: null });
    if (this.props.onNavigateHome) {
      this.props.onNavigateHome();
    } else if (typeof window !== 'undefined') {
      window.location.hash = '#/';
    }
  };

  render() {
    if (this.state.hasError) {
      return (
        <div
          role="alert"
          className="rounded-geist border border-status-err/40 bg-surface-1 p-6 max-w-lg mx-auto my-8 text-center"
        >
          <div className="inline-flex items-center justify-center w-10 h-10 rounded-full bg-status-err-bg text-status-err mb-3">
            <AlertTriangle className="w-5 h-5" />
          </div>
          <h2 className="text-[16px] leading-[22px] font-semibold text-foreground">
            {this.props.fallbackTitle ?? 'Something went wrong'}
          </h2>
          <p className="text-[13px] leading-5 text-foreground-secondary mt-1.5">
            {this.state.error?.message || 'An unexpected rendering error occurred in this view.'}
          </p>
          <div className="mt-4 flex items-center justify-center gap-2">
            <Button type="button" variant="primary" onClick={this.handleRetry}>
              <RotateCcw className="w-3.5 h-3.5" />
              Retry
            </Button>
            <Button type="button" variant="outline" onClick={this.handleGoHome}>
              <Home className="w-3.5 h-3.5" />
              Back to Dashboard
            </Button>
          </div>
        </div>
      );
    }

    return this.props.children;
  }
}
