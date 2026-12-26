import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { Section } from "../../components/Section";
import { BookRow } from "../reading/BookRow";

/** Unread books worth reading next, each with why. */
export function ReadNext() {
  const { t } = useTranslation();
  const suggestions = useQuery({
    queryKey: ["recommendations"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/recommendations", { params: { query: { limit: 6 } } });
      if (!data) throw new Error("recommendations failed");
      return data;
    },
  });
  if (!suggestions.data?.length) return null;
  return (
    <Section
      title={t("home.readNext")}
      aside={
        <Link to="/discover" className="text-sm text-accent underline">
          {t("discover.title")}
        </Link>
      }
    >
      <ul className="grid gap-3 sm:grid-cols-2">
        {suggestions.data.map((s) => (
          <li key={s.work_id} className="min-w-0">
            <BookRow
              book={s}
              note={s.reasons.map((r) => t(`home.why.${r.kind}`, { name: r.name })).join(" · ")}
            />
          </li>
        ))}
      </ul>
    </Section>
  );
}
