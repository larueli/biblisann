import type { QueryClient } from "@tanstack/react-query";
import {
  createRootRouteWithContext,
  createRoute,
  createRouter,
  Link,
  Outlet,
  redirect,
} from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { AuthorizePage } from "../features/auth/AuthorizePage";
import { InvitePage } from "../features/auth/InvitePage";
import { LoginPage } from "../features/auth/LoginPage";
import { ResetPage } from "../features/auth/ResetPage";
import { sessionQuery } from "../features/auth/session";
import { BookPage } from "../features/book/BookPage";
import { DiscoverPage } from "../features/discover/DiscoverPage";
import { HomePage } from "../features/home/HomePage";
import { LabelsPage } from "../features/labels/LabelsPage";
import { LibraryPage } from "../features/library/LibraryPage";
import { ListsPage } from "../features/lists/ListsPage";
import { LoansPage } from "../features/loans/LoansPage";
import { NamesPage } from "../features/names/NamesPage";
import { PhotoPage } from "../features/photo/PhotoPage";
import { ReadingPage } from "../features/reading/ReadingPage";
import { ScanPage } from "../features/scan/ScanPage";
import {
  AccountSettings,
  AdminSettings,
  DataSettings,
  SharingSettings,
} from "../features/settings/SettingsPage";
import { PlaceRedirect } from "../features/shelves/PlaceRedirect";
import { ShelvesPage } from "../features/shelves/ShelvesPage";
import { StatsPage } from "../features/stats/StatsPage";
import { MorePage, Shell } from "./Nav";

function NotFound() {
  const { t } = useTranslation();
  return (
    <main className="mx-auto max-w-xl p-6">
      <h1 className="text-2xl font-bold">{t("notFound.title")}</h1>
      <Link to="/" className="mt-4 inline-block underline">
        {t("notFound.back")}
      </Link>
    </main>
  );
}

interface RouterContext {
  queryClient: QueryClient;
}

async function requireSession(queryClient: QueryClient) {
  const session = await queryClient.fetchQuery(sessionQuery);
  if (!session)
    throw redirect({
      to: "/login",
      search: { next: window.location.pathname + window.location.search },
    });
}

const rootRoute = createRootRouteWithContext<RouterContext>()({
  component: Outlet,
  notFoundComponent: NotFound,
});
const loginRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/login",
  validateSearch: (s: Record<string, unknown>): { next?: string; sso?: string } => ({
    ...(typeof s.next === "string" ? { next: s.next } : {}),
    ...(typeof s.sso === "string" ? { sso: s.sso } : {}),
  }),
  component: LoginPage,
});
const resetRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/reset",
  component: ResetPage,
});
const resetPasswordRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/reset-password",
  component: ResetPage,
});
const inviteRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/invite",
  validateSearch: (s: Record<string, unknown>): { token?: string } =>
    typeof s.token === "string" ? { token: s.token } : {},
  component: InvitePage,
});
const indexRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/",
  beforeLoad: ({ context }) => requireSession(context.queryClient),
  component: inShell(HomePage),
});
function inShell(Page: () => React.JSX.Element) {
  return function Wrapped() {
    return (
      <Shell>
        <Page />
      </Shell>
    );
  };
}

const guarded = <P extends string>(path: P, component: () => React.JSX.Element) =>
  createRoute({
    getParentRoute: () => rootRoute,
    path,
    beforeLoad: ({ context }) => requireSession(context.queryClient),
    component,
  });
const bookRoute = guarded("/book/$instanceId", inShell(BookPage));
const libraryRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/library",
  // "Books by" an author, reached from a book.
  validateSearch: (s: Record<string, unknown>): { author?: string; by?: string } => ({
    ...(typeof s.author === "string" ? { author: s.author } : {}),
    ...(typeof s.by === "string" ? { by: s.by } : {}),
  }),
  beforeLoad: ({ context }) => requireSession(context.queryClient),
  component: inShell(LibraryPage),
});
const discoverRoute = guarded("/discover", inShell(DiscoverPage));
const listsRoute = guarded("/lists", inShell(ListsPage));
const labelsRoute = guarded("/labels", inShell(LabelsPage));
const loansRoute = guarded("/loans", inShell(LoansPage));
const readingRoute = guarded("/reading", inShell(ReadingPage));
const moreRoute = guarded("/more", inShell(MorePage));
// Places are managed on the shelves screen; old links keep working.
const placesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/places",
  beforeLoad: () => {
    throw redirect({ to: "/shelves" });
  },
});
const settingsRoute = guarded("/settings", inShell(AccountSettings));
const sharingRoute = guarded("/settings/sharing", inShell(SharingSettings));
const dataRoute = guarded("/settings/data", inShell(DataSettings));
const adminRoute = guarded("/settings/admin", inShell(AdminSettings));
const statsRoute = guarded("/stats", inShell(StatsPage));
const namesRoute = guarded("/names", inShell(NamesPage));
const shelvesRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/shelves",
  validateSearch: (s: Record<string, unknown>): { place?: string } =>
    typeof s.place === "string" ? { place: s.place } : {},
  beforeLoad: ({ context }) => requireSession(context.queryClient),
  component: inShell(ShelvesPage),
});

const scanRoute = createRoute({
  getParentRoute: () => rootRoute,
  path: "/scan/$libraryId",
  validateSearch: (s: Record<string, unknown>): { place?: string } =>
    typeof s.place === "string" ? { place: s.place } : {},
  beforeLoad: ({ context }) => requireSession(context.queryClient),
  component: ScanPage,
});

const photoRoute = guarded("/photo/$libraryId", inShell(PhotoPage));

const placeRedirectRoute = guarded("/p/$placeId", PlaceRedirect);

const authorizeRoute = guarded("/oauth/authorize", AuthorizePage);

const routeTree = rootRoute.addChildren([
  loginRoute,
  resetRoute,
  resetPasswordRoute,
  inviteRoute,
  authorizeRoute,
  indexRoute,
  scanRoute,
  photoRoute,
  placeRedirectRoute,
  bookRoute,
  libraryRoute,
  discoverRoute,
  listsRoute,
  labelsRoute,
  loansRoute,
  readingRoute,
  moreRoute,
  placesRoute,
  settingsRoute,
  sharingRoute,
  dataRoute,
  adminRoute,
  namesRoute,
  shelvesRoute,
  statsRoute,
]);

export function createAppRouter(queryClient: QueryClient) {
  return createRouter({ routeTree, context: { queryClient } });
}

declare module "@tanstack/react-router" {
  interface Register {
    router: ReturnType<typeof createAppRouter>;
  }
}
