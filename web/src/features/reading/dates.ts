import { useTranslation } from "react-i18next";

interface ReadingDates {
  status?: string;
  started_on?: string;
  finished_on?: string;
}

/** The dates of a reading in the reader's language. API dates are days, so they are read as UTC. */
export function useReadingDates() {
  const { t, i18n } = useTranslation();
  const format = new Intl.DateTimeFormat(i18n.language, { dateStyle: "medium", timeZone: "UTC" });
  return ({ status, started_on: started, finished_on: finished }: ReadingDates) => {
    if (started && finished) return format.formatRange(new Date(started), new Date(finished));
    if (finished) {
      const key = status === "abandoned" ? "history.stopped" : "history.finished";
      return t(key, { date: format.format(new Date(finished)) });
    }
    if (started) return t("history.started", { date: format.format(new Date(started)) });
    return "";
  };
}
