import * as React from 'react';
import { TriangleAlert } from 'lucide-react';
import { Button } from '@/components/ui/button';
import { EmptyState } from '@/components/ui/empty-state';

interface PageBoundaryProps {
  /** A new value tries to draw the page again. */
  resetKey: string;
  children: React.ReactNode;
}

export class PageBoundary extends React.Component<PageBoundaryProps, { failed: boolean }> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidUpdate(previous: PageBoundaryProps) {
    if (this.state.failed && previous.resetKey !== this.props.resetKey) this.setState({ failed: false });
  }

  render() {
    if (!this.state.failed) return this.props.children;
    return (
      <EmptyState
        icon={<TriangleAlert />}
        title="This page could not be shown"
        description="Reload to try again."
        action={<Button variant="secondary" onClick={() => window.location.reload()}>Reload</Button>}
      />
    );
  }
}
