import { Component, type ReactNode } from "react";

interface MapLoadBoundaryProps {
  /** Shown instead of the map when its code cannot be loaded or fails. */
  fallback: ReactNode;
  children: ReactNode;
}

/**
 * The map is supplementary, so a map that cannot be loaded leaves the rest of
 * the page, including its text equivalent, in place.
 */
export class MapLoadBoundary extends Component<
  MapLoadBoundaryProps,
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
