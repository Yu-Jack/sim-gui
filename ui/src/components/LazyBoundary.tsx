import React, { Suspense } from 'react';

class LoadErrorBoundary extends React.Component<{ children: React.ReactNode }, { failed: boolean }> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  componentDidCatch(error: Error) {
    console.error('Failed to load page', error);
  }

  render() {
    if (this.state.failed) {
      return (
        <div role="alert" className="p-6 text-red-700">
          This page could not be loaded.{' '}
          <button className="underline" onClick={() => window.location.reload()}>Reload page</button>
        </div>
      );
    }
    return this.props.children;
  }
}

export function LazyBoundary({ children }: { children: React.ReactNode }) {
  return (
    <LoadErrorBoundary>
      <Suspense fallback={<div role="status" className="p-6 text-gray-500">Loading...</div>}>
        {children}
      </Suspense>
    </LoadErrorBoundary>
  );
}
