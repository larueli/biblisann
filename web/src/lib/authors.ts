/** The names in a field where several are separated by commas. */
export const authorNames = (authors: string) =>
  authors
    .split(",")
    .map((a) => a.trim())
    .filter(Boolean);
