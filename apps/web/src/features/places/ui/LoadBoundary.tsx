import { Component, type ReactNode } from "react";

interface LoadBoundaryProps {
  /** Shown instead of the children when their code cannot be loaded or fails. */
  fallback: ReactNode;
  children: ReactNode;
}

/**
 * Catches a failed load of lazy code and shows a notice in its place. A new
 * `key` starts the children again.
 */
export class LoadBoundary extends Component<
  LoadBoundaryProps,
  { failed: boolean }
> {
  state = { failed: false };

  static getDerivedStateFromError() {
    return { failed: true };
  }

  render() {
    return this.state.failed ? this.props.fallback : this.props.children;
  }
}
