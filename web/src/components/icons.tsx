// The few line icons the shell needs, drawn here to avoid a dependency. Decorative: the text next to
// them carries the meaning, so they are hidden from assistive technology.
function Icon({ d }: { d: string }) {
  return (
    <svg
      viewBox="0 0 24 24"
      fill="none"
      stroke="currentColor"
      strokeWidth="1.8"
      strokeLinecap="round"
      strokeLinejoin="round"
      className="size-5 shrink-0"
      aria-hidden="true"
    >
      <path d={d} />
    </svg>
  );
}

export const LibraryIcon = () => <Icon d="M5 4v16M9 4v16M13 5l5 14M3 21h18" />;
export const ScanIcon = () => (
  <Icon d="M4 8V5a1 1 0 0 1 1-1h3M16 4h3a1 1 0 0 1 1 1v3M20 16v3a1 1 0 0 1-1 1h-3M8 20H5a1 1 0 0 1-1-1v-3M8 9v6M12 9v6M16 9v6" />
);
export const ShelvesIcon = () => <Icon d="M3 10h18M3 20h18M6 10V5M10 10V4M15 20v-6M18 20v-7" />;
export const LoansIcon = () => <Icon d="M4 8h13l-3-3M20 16H7l3 3" />;
export const ListsIcon = () => <Icon d="M9 6h11M9 12h11M9 18h11M4 6h.01M4 12h.01M4 18h.01" />;
export const LabelsIcon = () => <Icon d="M3 3h8l10 10-8 8L3 11zM7.5 7.5h.01" />;
export const SettingsIcon = () => <Icon d="M4 7h10M18 7h2M4 17h2M10 17h10M16 5v4M8 15v4" />;
export const DiscoverIcon = () => (
  <Icon d="M12 21a9 9 0 1 0 0-18 9 9 0 0 0 0 18zM15.5 8.5l-2 5-5 2 2-5z" />
);
export const StatsIcon = () => <Icon d="M4 20h16M7 20v-8M12 20V5M17 20v-11" />;
export const MoreIcon = () => <Icon d="M5 12h.01M12 12h.01M19 12h.01" />;
export const HomeIcon = () => <Icon d="M4 11l8-7 8 7M6 10v10h12V10M10 20v-5h4v5" />;
export const ReadingIcon = () => (
  <Icon d="M12 6c-2-1.5-5-2-8-1.5v13c3-.5 6 0 8 1.5 2-1.5 5-2 8-1.5v-13c-3-.5-6 0-8 1.5zM12 6v13" />
);
