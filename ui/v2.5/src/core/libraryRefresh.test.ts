// The refresh after a finished scan or clean, against a real Apollo client
// whose network answers only when the test says so.
import { describe, expect, it } from "vitest";
import {
  ApolloClient,
  ApolloLink,
  FetchResult,
  InMemoryCache,
  Observable,
  gql,
} from "@apollo/client/core";
import {
  PageVisibility,
  createLibraryRefresher,
  refreshLibraryData,
} from "./libraryRefresh";

const SCENE_COUNT = gql`
  query SceneCount {
    findScenes {
      count
    }
  }
`;

function heldNetwork() {
  const waiting: Array<(result: FetchResult) => void> = [];
  const link = new ApolloLink(
    () =>
      new Observable<FetchResult>((observer) => {
        waiting.push((result) => {
          observer.next(result);
          observer.complete();
        });
      })
  );
  return {
    link,
    requests: () => waiting.length,
    answerAll(count: number) {
      for (const answer of waiting.splice(0)) {
        answer({
          data: {
            findScenes: { __typename: "FindScenesResultType", count },
          },
        });
      }
    },
  };
}

function newClient(link: ApolloLink) {
  return new ApolloClient({ link, cache: new InMemoryCache() });
}

const later = (ms: number) => new Promise((resolve) => setTimeout(resolve, ms));
const settle = () => later(0);

describe("refreshLibraryData", () => {
  it("lets a query that is still loading finish with its answer", async () => {
    const network = heldNetwork();
    const client = newClient(network.link);
    const loading = client
      .query<{ findScenes: { count: number } }>({ query: SCENE_COUNT })
      .then(
        (result) => ({ count: result.data.findScenes.count }),
        (error: Error) => ({ error: error.message })
      );
    await settle();

    refreshLibraryData(client).catch(() => undefined);
    // The answer arrives a little later, as a real server's would.
    await later(20);
    network.answerAll(7);

    expect(await loading).toEqual({ count: 7 });
  });

  it("loads what is on screen again, so it shows the scanned library", async () => {
    const network = heldNetwork();
    const client = newClient(network.link);
    const counts: number[] = [];
    client
      .watchQuery<{ findScenes: { count: number } }>({ query: SCENE_COUNT })
      .subscribe((result) => {
        if (result.data) counts.push(result.data.findScenes.count);
      });
    await settle();
    network.answerAll(7);
    await settle();

    await refreshLibraryData(client);
    await later(20);
    network.answerAll(9);
    await settle();

    expect(counts.at(-1)).toBe(9);
  });
});

function fakePage(visible: boolean) {
  const listeners: Array<() => void> = [];
  const page: PageVisibility = {
    isVisible: () => visible,
    onBecameVisible: (listener) => listeners.push(listener),
  };
  return {
    page,
    show() {
      visible = true;
      for (const listener of listeners) listener();
    },
    hide() {
      visible = false;
    },
  };
}

function countingRefresh() {
  const calls = { started: 0 };
  const refresh = () => {
    calls.started += 1;
    return Promise.resolve();
  };
  return { calls, refresh };
}

describe("createLibraryRefresher", () => {
  it("refreshes a tab on screen as soon as the library changed", async () => {
    const { page } = fakePage(true);
    const { calls, refresh } = countingRefresh();

    createLibraryRefresher(refresh, page).libraryChanged();
    await settle();

    expect(calls.started).toBe(1);
  });

  it("leaves a background tab alone until you switch to it", async () => {
    const tab = fakePage(false);
    const { calls, refresh } = countingRefresh();

    createLibraryRefresher(refresh, tab.page).libraryChanged();
    await settle();
    const whileHidden = calls.started;
    tab.show();
    await settle();

    expect([whileHidden, calls.started]).toEqual([0, 1]);
  });

  it("refreshes a background tab once, however many scans ended meanwhile", async () => {
    const tab = fakePage(false);
    const { calls, refresh } = countingRefresh();
    const refresher = createLibraryRefresher(refresh, tab.page);

    refresher.libraryChanged();
    refresher.libraryChanged();
    refresher.libraryChanged();
    tab.show();
    await settle();
    tab.hide();
    tab.show();
    await settle();

    expect(calls.started).toBe(1);
  });

  it("runs one refresh at a time and one more for scans that ended during it", async () => {
    const { page } = fakePage(true);
    const finish: Array<() => void> = [];
    let started = 0;
    const refresh = () => {
      started += 1;
      return new Promise<void>((resolve) => finish.push(resolve));
    };
    const refresher = createLibraryRefresher(refresh, page);

    refresher.libraryChanged();
    refresher.libraryChanged();
    refresher.libraryChanged();
    await settle();
    const duringFirst = started;
    finish.shift()?.();
    await settle();
    finish.shift()?.();
    await settle();

    expect([duringFirst, started]).toEqual([1, 2]);
  });

  it("refreshes again for a scan that ends after the last refresh finished", async () => {
    const { page } = fakePage(true);
    const { calls, refresh } = countingRefresh();
    const refresher = createLibraryRefresher(refresh, page);

    refresher.libraryChanged();
    await settle();
    refresher.libraryChanged();
    await settle();

    expect(calls.started).toBe(2);
  });
});
