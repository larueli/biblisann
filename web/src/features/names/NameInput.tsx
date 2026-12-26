import { useQuery } from "@tanstack/react-query";
import { useId } from "react";
import { api } from "../../api/client";
import { field } from "../../app/ui";

export type NameKind = "authors" | "series";

/** A field that proposes existing authors or series, so a book joins them instead of a near copy. */
export function NameInput({
  kind,
  label,
  value,
  onChange,
}: {
  kind: NameKind;
  label: string;
  value: string;
  onChange: (value: string) => void;
}) {
  const id = useId();
  const q = value.trim();
  const matches = useQuery({
    queryKey: ["names", kind, "search", q],
    enabled: q.length >= 2,
    queryFn: async () => {
      const options = { params: { query: { q } } };
      const { data } =
        kind === "authors"
          ? await api.GET("/v1/authors", options)
          : await api.GET("/v1/series", options);
      return data ?? [];
    },
  });
  return (
    <>
      <input
        className={field}
        list={id}
        value={value}
        onChange={(e) => onChange(e.target.value)}
        aria-label={label}
        placeholder={label}
        autoComplete="off"
      />
      <datalist id={id}>
        {matches.data?.map((m) => (
          <option key={m.id} value={m.name} />
        ))}
      </datalist>
    </>
  );
}
