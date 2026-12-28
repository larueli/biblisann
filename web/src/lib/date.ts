/** A publication date as precisely as it is known: "2004", "May 2004" or "12 May 2004". */
export function releaseDate(
  language: string,
  year: number | undefined,
  month?: number,
  day?: number,
): string | undefined {
  if (!year) return undefined;
  if (!month) return String(year);
  return new Intl.DateTimeFormat(language, {
    year: "numeric",
    month: "long",
    day: day ? "numeric" : undefined,
    timeZone: "UTC",
  }).format(Date.UTC(year, month - 1, day || 1));
}
