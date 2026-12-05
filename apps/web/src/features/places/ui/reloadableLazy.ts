import { lazy, type ComponentType, type LazyExoticComponent } from "react";

/**
 * A lazy component that can load again after a failure. React keeps the
 * rejected import of a lazy component and would show the same failure again,
 * so the first use after a failed load gets a new component and a new load.
 * Every other use gets the shared one, which keeps what it has loaded.
 */
export function createReloadableLazy<Props>(
  load: () => Promise<{ default: ComponentType<Props> }>,
): () => LazyExoticComponent<ComponentType<Props>> {
  let failed = false;
  let current = create();

  function create() {
    failed = false;
    return lazy(() =>
      load().catch((error: unknown) => {
        failed = true;
        throw error;
      }),
    );
  }

  return () => {
    if (failed) current = create();
    return current;
  };
}
