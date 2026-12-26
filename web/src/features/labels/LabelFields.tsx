import { useTranslation } from "react-i18next";
import { field } from "../../app/ui";
import { colors, type LabelColor } from "./queries";

/** The name and colour of a label, for creating and editing one. */
export function LabelFields({
  nameLabel,
  name,
  color,
  onName,
  onColor,
}: {
  nameLabel: string;
  name: string;
  color: LabelColor;
  onName: (name: string) => void;
  onColor: (color: LabelColor) => void;
}) {
  const { t } = useTranslation();
  return (
    <>
      <input
        className={`${field} min-w-0 flex-1 basis-40`}
        required
        maxLength={100}
        value={name}
        onChange={(e) => onName(e.target.value)}
        aria-label={nameLabel}
        placeholder={nameLabel}
      />
      <select
        className={`${field} sm:w-auto`}
        aria-label={t("labels.colour")}
        value={color}
        onChange={(e) => onColor(e.target.value as LabelColor)}
      >
        {colors.map((c) => (
          <option key={c} value={c}>
            {t(`labels.colours.${c}`)}
          </option>
        ))}
      </select>
    </>
  );
}
