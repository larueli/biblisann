import { useMutation } from "@tanstack/react-query";
import { useTranslation } from "react-i18next";
import { muted, secondary } from "../../../app/ui";
import { readCover } from "./readCover";

/** A picture of the cover, and the lines read on it, each to be put where it belongs. */
export function CoverLines({
  onTitle,
  onAuthor,
}: {
  onTitle: (line: string) => void;
  onAuthor: (line: string) => void;
}) {
  const { t } = useTranslation();
  const read = useMutation({ mutationFn: readCover });
  return (
    <div className="flex flex-col gap-2">
      <label className={`${secondary} cursor-pointer self-start`}>
        {t("scan.readCover")}
        <input
          type="file"
          accept="image/*"
          capture="environment"
          className="sr-only"
          onChange={(e) => {
            const file = e.target.files?.[0];
            e.target.value = ""; // the same picture can be chosen again
            if (file) read.mutate(file);
          }}
        />
      </label>
      {read.isPending && <p role="status">{t("scan.reading")}</p>}
      {read.isError && <p role="alert">{t("scan.readFailed")}</p>}
      {read.data?.length === 0 && <p role="alert">{t("scan.noText")}</p>}
      {read.data && read.data.length > 0 && (
        <>
          <p className={muted}>{t("scan.tapLines")}</p>
          <ul className="flex flex-col gap-1">
            {[...new Set(read.data)].map((line) => (
              <li key={line} className="flex items-center gap-2">
                <span className="min-w-0 flex-1 break-words">{line}</span>
                <button
                  type="button"
                  className={secondary}
                  aria-label={t("scan.useAsTitle", { line })}
                  onClick={() => onTitle(line)}
                >
                  {t("scan.bookTitle")}
                </button>
                <button
                  type="button"
                  className={secondary}
                  aria-label={t("scan.useAsAuthor", { line })}
                  onClick={() => onAuthor(line)}
                >
                  {t("scan.author")}
                </button>
              </li>
            ))}
          </ul>
        </>
      )}
    </div>
  );
}
