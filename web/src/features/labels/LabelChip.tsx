import type { Label, LabelColor } from "./queries";

const dots: Record<LabelColor, string> = {
  gray: "bg-gray-500",
  red: "bg-red-500",
  orange: "bg-orange-500",
  amber: "bg-amber-400",
  green: "bg-green-600",
  teal: "bg-teal-500",
  blue: "bg-blue-500",
  purple: "bg-purple-500",
  pink: "bg-pink-500",
};

/** The colour is an extra: the name alone says which label it is. */
export function LabelDot({ color }: { color: LabelColor }) {
  return <span aria-hidden="true" className={`size-2.5 shrink-0 rounded-full ${dots[color]}`} />;
}

export function LabelChip({ label }: { label: Label }) {
  return (
    <span className="inline-flex max-w-full items-center gap-1.5 rounded-full border border-line bg-surface px-2.5 py-0.5 text-sm">
      <LabelDot color={label.color} />
      <span className="truncate">{label.name}</span>
    </span>
  );
}
