import { useTranslation } from "react-i18next";
import type { Schemas } from "../../api/client";
import { field, secondary } from "../../app/ui";
import { NameInput } from "../names/NameInput";

export type Contributor = Schemas["ContributorBody"];

export const roles: Contributor["role"][] = [
  "translator",
  "illustrator",
  "colorist",
  "cover_artist",
  "preface",
  "editor",
  "other",
];

/** Who else took part in a book: a role and a name for each, and what an "other" one did. */
export function ContributorFields({
  value,
  onChange,
}: {
  value: Contributor[];
  onChange: (value: Contributor[]) => void;
}) {
  const { t } = useTranslation();
  const change = (at: number, part: Partial<Contributor>) =>
    onChange(value.map((c, i) => (i === at ? { ...c, ...part } : c)));
  return (
    <>
      {value.map((c, i) => (
        // biome-ignore lint/suspicious/noArrayIndexKey: the position is the identity of a row
        <div key={i} className="flex flex-wrap items-center gap-2">
          <select
            className={field}
            aria-label={t("contributors.role", { n: i + 1 })}
            value={c.role}
            onChange={(e) => change(i, { role: e.target.value as Contributor["role"] })}
          >
            {roles.map((role) => (
              <option key={role} value={role}>
                {t(`contributors.roles.${role}`)}
              </option>
            ))}
          </select>
          <NameInput
            kind="authors"
            label={t("contributors.name", { n: i + 1 })}
            value={c.name}
            onChange={(name) => change(i, { name })}
          />
          {c.role === "other" && (
            <input
              className={field}
              maxLength={100}
              required
              aria-label={t("contributors.label", { n: i + 1 })}
              placeholder={t("contributors.label", { n: i + 1 })}
              value={c.label ?? ""}
              onChange={(e) => change(i, { label: e.target.value })}
            />
          )}
          <button
            type="button"
            className={secondary}
            aria-label={t("contributors.remove", { n: i + 1 })}
            onClick={() => onChange(value.filter((_, j) => j !== i))}
          >
            ×
          </button>
        </div>
      ))}
      <button
        type="button"
        className={`${secondary} self-start`}
        onClick={() => onChange([...value, { name: "", role: "translator" }])}
      >
        {t("contributors.add")}
      </button>
    </>
  );
}
