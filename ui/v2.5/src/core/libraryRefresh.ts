import type { ApolloClient } from "@apollo/client";

// After a scan or clean the library has changed, so the cached answers are
// dropped. Unlike client.resetStore(), this lets queries that are still
// loading finish: resetStore() cancels them, and their callers show Apollo's
// error 42 ("Store reset while query was in flight").
export async function refreshLibraryData(client: ApolloClient<unknown>) {
  await client.cache.reset();
}

// Whether the tab is on screen, and a way to hear when it comes back.
export interface PageVisibility {
  isVisible(): boolean;
  onBecameVisible(listener: () => void): void;
}

export function createLibraryRefresher(
  refresh: () => Promise<unknown>,
  page: PageVisibility
) {
  let stale = false;
  let running = false;
  let again = false;

  // One refresh at a time; scans that end during it lead to one more.
  async function run() {
    if (running) {
      again = true;
      return;
    }
    running = true;
    try {
      do {
        again = false;
        await refresh();
      } while (again);
    } finally {
      running = false;
    }
  }

  page.onBecameVisible(() => {
    if (!stale) return;
    stale = false;
    void run();
  });

  return {
    libraryChanged() {
      if (!page.isVisible()) {
        stale = true;
        return;
      }
      void run();
    },
  };
}
