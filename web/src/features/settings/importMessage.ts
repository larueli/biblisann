import type { TFunction } from "i18next";

/** What an import brought in, including the attached files this server would not take. */
export function importMessage(
  t: TFunction,
  report: { libraries: number; instances: number; files: number; files_skipped: number },
): string {
  const parts = [t("account.imported", { libraries: report.libraries, books: report.instances })];
  if (report.files > 0) parts.push(t("account.importedFiles", { count: report.files }));
  if (report.files_skipped > 0) {
    parts.push(t("account.skippedFiles", { count: report.files_skipped }));
  }
  return parts.join(" ");
}
