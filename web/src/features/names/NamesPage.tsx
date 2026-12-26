import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage, type Schemas } from "../../api/client";
import { field, muted, primary, secondary } from "../../app/ui";
import { Section } from "../../components/Section";
import { Dialog, DialogContent, DialogDescription, DialogTitle } from "../../components/ui/dialog";
import { useSession } from "../auth/session";
import type { NameKind } from "./NameInput";

type Ref = Schemas["NameRefBody"];
/** A merge waiting for confirmation: "other" disappears into "keep". */
type Merge = { keep: { id: string; name: string }; other: { id: string; name: string } };

const card = "flex flex-col gap-2 rounded-lg border border-line p-3";
const kinds: NameKind[] = ["authors", "series"];

/** Administrators tidy the authors and series shared by every library. */
export function NamesPage() {
  const { t } = useTranslation();
  const isAdmin = useSession().data?.user.is_admin === true;
  const [kind, setKind] = useState<NameKind>("authors");
  if (!isAdmin)
    return (
      <main>
        <p role="alert">{t("settings.adminOnly")}</p>
      </main>
    );
  return (
    <main className="flex flex-col gap-6">
      <header className="flex flex-col gap-2">
        <Link to="/settings/admin" className="underline">
          {t("names.back")}
        </Link>
        <h1 className="text-2xl font-bold">{t("names.title")}</h1>
        <p className={muted}>{t("names.help")}</p>
        <div className="flex gap-2">
          {kinds.map((k) => (
            <button
              key={k}
              type="button"
              aria-pressed={kind === k}
              className={kind === k ? primary : secondary}
              onClick={() => setKind(k)}
            >
              {t(`names.kind.${k}`)}
            </button>
          ))}
        </div>
      </header>
      <Names key={kind} kind={kind} />
    </main>
  );
}

function Names({ kind }: { kind: NameKind }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [selected, setSelected] = useState<string | null>(null);
  const [merge, setMerge] = useState<Merge | null>(null);
  const duplicates = useQuery({
    queryKey: ["names", kind, "duplicates"],
    queryFn: async () => {
      const { data, error } = await api.GET("/v1/admin/names/{kind}/duplicates", {
        params: { path: { kind } },
      });
      if (!data) throw new Error(problemMessage(error));
      return data;
    },
  });
  // Names are written all over the library: everything on screen may have changed.
  const refresh = () => qc.invalidateQueries();
  const dismiss = useMutation({
    mutationFn: async ({ a, b }: { a: string; b: string }) => {
      const { error } = await api.POST("/v1/admin/names/{kind}/{id}/not-same", {
        params: { path: { kind, id: a } },
        body: { other_id: b },
      });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: refresh,
  });
  const confirmed = useMutation({
    mutationFn: async ({ keep, other }: Merge) => {
      const { error } = await api.POST("/v1/admin/names/{kind}/{id}/merge", {
        params: { path: { kind, id: keep.id } },
        body: { other_id: other.id },
      });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: async (_, { other }) => {
      if (selected === other.id) setSelected(null);
      await refresh();
    },
    onSettled: () => setMerge(null),
  });
  const error = duplicates.error ?? dismiss.error ?? confirmed.error;

  const side = (record: Ref, other: Ref) => (
    <div className="flex min-w-0 flex-col items-start gap-1">
      <strong className="break-words">{record.name}</strong>
      <span className={muted}>{t("names.books", { count: record.books })}</span>
      <span className={`${muted} break-words`}>{record.titles.join(", ")}</span>
      <button type="button" className={secondary} onClick={() => setMerge({ keep: record, other })}>
        {t("names.keep", { name: record.name })}
      </button>
    </div>
  );

  return (
    <>
      {error && <p role="alert">{error.message}</p>}
      <Section title={t("names.duplicates")}>
        {duplicates.data?.length === 0 && <p className={muted}>{t("names.noDuplicates")}</p>}
        <ul className="flex flex-col gap-3">
          {duplicates.data?.map(({ a, b }) => (
            <li key={`${a.id}${b.id}`} className={card}>
              <div className="grid gap-3 sm:grid-cols-2">
                {side(a, b)}
                {side(b, a)}
              </div>
              <button
                type="button"
                className={`${secondary} self-start`}
                onClick={() => dismiss.mutate({ a: a.id, b: b.id })}
              >
                {t("names.notSame")}
              </button>
            </li>
          ))}
        </ul>
      </Section>
      <Section title={t("names.find")}>
        <Search
          kind={kind}
          label={t("names.search")}
          list={t("names.matches")}
          onPick={setSelected}
        >
          {(name) => t("names.edit", { name })}
        </Search>
        {selected && <Editor key={selected} kind={kind} id={selected} onMerge={setMerge} />}
      </Section>
      <Dialog open={merge !== null} onOpenChange={(open) => !open && setMerge(null)}>
        {merge && (
          <DialogContent>
            <DialogTitle className="text-lg font-semibold">{t("names.mergeTitle")}</DialogTitle>
            <DialogDescription>
              {t("names.mergeWarning", { keep: merge.keep.name, other: merge.other.name })}
            </DialogDescription>
            <div className="flex justify-end gap-2">
              <button type="button" className={secondary} onClick={() => setMerge(null)}>
                {t("names.cancel")}
              </button>
              <button
                type="button"
                className={primary}
                disabled={confirmed.isPending}
                onClick={() => confirmed.mutate(merge)}
              >
                {t("names.merge")}
              </button>
            </div>
          </DialogContent>
        )}
      </Dialog>
    </>
  );
}

/** Finds a record by part of one of its spellings. */
function Search({
  kind,
  label,
  list,
  except,
  onPick,
  children,
}: {
  kind: NameKind;
  label: string;
  list: string;
  except?: string;
  onPick: (id: string, name: string) => void;
  children: (name: string) => string;
}) {
  const [q, setQ] = useState("");
  const matches = useQuery({
    queryKey: ["names", kind, "search", q.trim()],
    queryFn: async () => {
      const options = { params: { query: { q: q.trim() } } };
      const { data } =
        kind === "authors"
          ? await api.GET("/v1/authors", options)
          : await api.GET("/v1/series", options);
      return data ?? [];
    },
  });
  return (
    <div className="flex flex-col gap-2">
      <input
        className={field}
        type="search"
        value={q}
        onChange={(e) => setQ(e.target.value)}
        aria-label={label}
        placeholder={label}
      />
      <ul className="flex flex-wrap gap-2" aria-label={list}>
        {matches.data
          ?.filter((m) => m.id !== except)
          .map((m) => (
            <li key={m.id}>
              <button
                type="button"
                className={secondary}
                aria-label={children(m.name)}
                onClick={() => onPick(m.id, m.name)}
              >
                {m.name}
              </button>
            </li>
          ))}
      </ul>
    </div>
  );
}

function Editor({
  kind,
  id,
  onMerge,
}: {
  kind: NameKind;
  id: string;
  onMerge: (merge: Merge) => void;
}) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [name, setName] = useState<string | null>(null);
  const record = useQuery({
    queryKey: ["names", kind, "record", id],
    queryFn: async () => {
      const { data, error } = await api.GET("/v1/admin/names/{kind}/{id}", {
        params: { path: { kind, id } },
      });
      if (!data) throw new Error(problemMessage(error));
      return data;
    },
  });
  const rename = useMutation({
    mutationFn: async (next: string) => {
      const { error } = await api.PATCH("/v1/admin/names/{kind}/{id}", {
        params: { path: { kind, id } },
        body: { name: next },
      });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: async () => {
      setName(null);
      await qc.invalidateQueries();
    },
  });
  const forget = useMutation({
    mutationFn: async (spelling: string) => {
      const { error } = await api.DELETE("/v1/admin/names/{kind}/{id}/spellings", {
        params: { path: { kind, id }, query: { name: spelling } },
      });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: () => qc.invalidateQueries({ queryKey: ["names"] }),
  });
  if (!record.data) return record.error ? <p role="alert">{record.error.message}</p> : null;
  const current = record.data.name;
  const error = rename.error ?? forget.error;
  return (
    <div className={card}>
      <h3 className="font-semibold">{current}</h3>
      <p className={muted}>
        {t("names.books", { count: record.data.books })} {record.data.titles.join(", ")}
      </p>
      <form
        className="flex gap-2"
        onSubmit={(e: FormEvent) => {
          e.preventDefault();
          rename.mutate((name ?? current).trim());
        }}
      >
        <input
          className={field}
          value={name ?? current}
          onChange={(e) => setName(e.target.value)}
          aria-label={t("names.name")}
        />
        <button type="submit" className={secondary}>
          {t("names.rename")}
        </button>
      </form>
      {error && <p role="alert">{error.message}</p>}
      <h4 className="font-semibold">{t("names.spellings")}</h4>
      <p className={muted}>{t("names.spellingsHelp")}</p>
      <ul className="flex flex-col gap-1">
        {record.data.spellings.map((s) => (
          <li key={s} className="flex items-center justify-between gap-2">
            <span className="break-words">{s}</span>
            {s !== current && (
              <button
                type="button"
                className={secondary}
                aria-label={t("names.forget", { name: s })}
                onClick={() => forget.mutate(s)}
              >
                {t("names.forgetShort")}
              </button>
            )}
          </li>
        ))}
      </ul>
      <h4 className="font-semibold">{t("names.mergeOther")}</h4>
      <Search
        kind={kind}
        label={t("names.searchOther")}
        list={t("names.others")}
        except={id}
        onPick={(other, otherName) =>
          onMerge({ keep: { id, name: current }, other: { id: other, name: otherName } })
        }
      >
        {(other) => t("names.mergeInto", { name: other })}
      </Search>
    </div>
  );
}
