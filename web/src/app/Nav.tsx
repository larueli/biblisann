import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import {
  DiscoverIcon,
  HomeIcon,
  LabelsIcon,
  LibraryIcon,
  ListsIcon,
  LoansIcon,
  MoreIcon,
  ReadingIcon,
  ScanIcon,
  SettingsIcon,
  ShelvesIcon,
  StatsIcon,
} from "../components/icons";
import { isOffline, useAuthActions, useSession } from "../features/auth/session";
import { LanguageSwitcher } from "../features/home/LanguageSwitcher";
import { useCurrentLibrary } from "../features/library/currentLibrary";
import { useOfflineSync } from "../offline/useOfflineSync";
import { Footer } from "./Footer";
import { muted, secondary } from "./ui";

const side =
  "flex items-center gap-3 rounded-lg px-3 py-2 text-subtle hover:bg-accent-soft [&.active]:bg-accent-soft [&.active]:font-semibold [&.active]:text-accent";
const bottom =
  "flex min-w-0 flex-1 flex-col items-center gap-0.5 py-2 text-xs text-subtle [&.active]:font-semibold [&.active]:text-accent";

/** Scanning adds to the current library, so the entry is inert until one exists. */
function ScanLink({ className }: { className: string }) {
  const { t } = useTranslation();
  const libraryId = useCurrentLibrary();
  const content = (
    <>
      <ScanIcon />
      <span>{t("nav.scan")}</span>
    </>
  );
  if (!libraryId) return <span className={`${className} opacity-50`}>{content}</span>;
  return (
    <Link to="/scan/$libraryId" params={{ libraryId }} className={className}>
      {content}
    </Link>
  );
}

function Account() {
  const { t } = useTranslation();
  const session = useSession();
  const { logout } = useAuthActions();
  return (
    <div className="flex flex-col items-start gap-3">
      <LanguageSwitcher />
      <span className={`${muted} break-all`}>{session.data?.user.email}</span>
      <button type="button" className={secondary} onClick={() => logout.mutate()}>
        {t("auth.signOut")}
      </button>
    </div>
  );
}

/** Side bar on wide screens, bottom bar (within thumb reach) on phones. */
export function Shell({ children }: { children: React.ReactNode }) {
  const { t } = useTranslation();
  const session = useSession().data;
  const libraryId = useCurrentLibrary();
  const offline = isOffline(session);
  useOfflineSync(offline ? undefined : session?.user.id, libraryId);
  const brand = (
    <Link to="/" className="font-display text-2xl font-bold text-accent">
      {t("app.name")}
    </Link>
  );
  return (
    <div className="md:flex">
      <aside className="sticky top-0 hidden h-dvh w-60 shrink-0 flex-col gap-6 overflow-y-auto border-r border-line bg-surface p-4 md:flex">
        {brand}
        <nav aria-label={t("nav.label")} className="flex flex-col gap-1">
          <Link to="/" className={side} activeOptions={{ exact: true }}>
            <HomeIcon />
            {t("nav.home")}
          </Link>
          <Link to="/library" className={side}>
            <LibraryIcon />
            {t("nav.library")}
          </Link>
          <ScanLink className={side} />
          <Link to="/shelves" className={side}>
            <ShelvesIcon />
            {t("nav.shelves")}
          </Link>
          <Link to="/reading" className={side}>
            <ReadingIcon />
            {t("nav.reading")}
          </Link>
          <Link to="/discover" className={side}>
            <DiscoverIcon />
            {t("nav.discover")}
          </Link>
          <Link to="/lists" className={side}>
            <ListsIcon />
            {t("nav.lists")}
          </Link>
          <Link to="/labels" className={side}>
            <LabelsIcon />
            {t("nav.labels")}
          </Link>
          <Link to="/loans" className={side}>
            <LoansIcon />
            {t("nav.loans")}
          </Link>
          <Link to="/stats" className={side}>
            <StatsIcon />
            {t("nav.stats")}
          </Link>
          <Link to="/settings" className={side}>
            <SettingsIcon />
            {t("nav.settings")}
          </Link>
        </nav>
        <div className="mt-auto">
          <Account />
        </div>
      </aside>
      <div className="mx-auto flex min-h-dvh w-full max-w-4xl min-w-0 flex-col gap-4 p-4 pb-24 md:p-8">
        <header className="md:hidden">{brand}</header>
        {offline && (
          <p role="status" className="rounded-lg bg-accent-soft p-3">
            {t("app.offline")}
          </p>
        )}
        {children}
        <Footer />
      </div>
      <nav
        aria-label={t("nav.label")}
        className="fixed inset-x-0 bottom-0 z-10 flex border-t border-line bg-surface pb-[env(safe-area-inset-bottom)] md:hidden"
      >
        <Link to="/" className={bottom} activeOptions={{ exact: true }}>
          <HomeIcon />
          {t("nav.home")}
        </Link>
        <Link to="/library" className={bottom}>
          <LibraryIcon />
          {t("nav.library")}
        </Link>
        <ScanLink className={bottom} />
        <Link to="/reading" className={bottom}>
          <ReadingIcon />
          {t("nav.reading")}
        </Link>
        <Link to="/more" className={bottom}>
          <MoreIcon />
          {t("nav.more")}
        </Link>
      </nav>
    </div>
  );
}

/** The entries that do not fit in the phone's bottom bar. */
export function MorePage() {
  const { t } = useTranslation();
  const card = "flex items-center gap-3 rounded-xl border border-line bg-surface px-4 py-3";
  return (
    <main className="flex flex-col gap-3">
      <h1 className="text-3xl">{t("nav.more")}</h1>
      <Link to="/shelves" className={card}>
        <ShelvesIcon />
        {t("nav.shelves")}
      </Link>
      <Link to="/loans" className={card}>
        <LoansIcon />
        {t("nav.loans")}
      </Link>
      <Link to="/discover" className={card}>
        <DiscoverIcon />
        {t("nav.discover")}
      </Link>
      <Link to="/lists" className={card}>
        <ListsIcon />
        {t("nav.lists")}
      </Link>
      <Link to="/labels" className={card}>
        <LabelsIcon />
        {t("nav.labels")}
      </Link>
      <Link to="/stats" className={card}>
        <StatsIcon />
        {t("nav.stats")}
      </Link>
      <Link to="/settings" className={card}>
        <SettingsIcon />
        {t("nav.settings")}
      </Link>
      <div className="md:hidden">
        <Account />
      </div>
    </main>
  );
}
