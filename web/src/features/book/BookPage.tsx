import { useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { Link, useParams } from "@tanstack/react-router";
import { type FormEvent, Fragment, useState } from "react";
import { useTranslation } from "react-i18next";
import { api, problemMessage, type Schemas } from "../../api/client";
import { field, muted, primary, secondary } from "../../app/ui";
import { Section } from "../../components/Section";
import { releaseDate } from "../../lib/date";
import { money } from "../../lib/money";
import { useSession } from "../auth/session";
import { Attachments } from "../files/Attachments";
import { LabelPicker } from "../labels/LabelPicker";
import { Cover } from "../library/Cover";
import { EditionEditor } from "../library/EditionEditor";
import { canRefresh } from "../library/RefreshButtons";
import { useLibraries } from "../library/useLibraries";
import { BookReadings } from "../reading/BookReadings";
import { useReadingChanged } from "../reading/queries";
import { CopyEditor, conditions } from "./CopyEditor";
import { Removed } from "./Removed";
import { ReviewForm } from "./ReviewForm";
import { ToCheck } from "./ToCheck";

const statuses = ["to_read", "reading", "read", "abandoned"] as const;
type Status = (typeof statuses)[number];

function useCopy(id: string) {
  return useQuery({
    queryKey: ["instance", id],
    queryFn: async () => {
      const { data, response } = await api.GET("/v1/instances/{id}", { params: { path: { id } } });
      if (response.status === 404) return null;
      if (!data) throw new Error("copy failed");
      return data;
    },
  });
}

function useEdition(id: string) {
  return useQuery({
    queryKey: ["edition", id],
    queryFn: async () => {
      const { data } = await api.GET("/v1/editions/{id}", { params: { path: { id } } });
      if (!data) throw new Error("edition failed");
      return data;
    },
  });
}

export function BookPage() {
  const { t } = useTranslation();
  const { instanceId } = useParams({ strict: false }) as { instanceId: string };
  const copy = useCopy(instanceId);
  const [removed, setRemoved] = useState("");
  if (removed === instanceId)
    return <Removed copyId={instanceId} onRestored={() => setRemoved("")} />;
  if (copy.data)
    return <Book key={copy.data.id} copy={copy.data} onRemoved={() => setRemoved(instanceId)} />;
  if (copy.isPending) return <p aria-busy="true">{t("common.loading")}</p>;
  return <p role="alert">{t("book.notFound")}</p>;
}

function Book({ copy, onRemoved }: { copy: Schemas["InstanceBody"]; onRemoved: () => void }) {
  const { t, i18n } = useTranslation();
  const edition = useEdition(copy.edition_id);
  const places = useQuery({
    queryKey: ["places", copy.library_id],
    queryFn: async () => {
      const { data } = await api.GET("/v1/libraries/{id}/places", {
        params: { path: { id: copy.library_id } },
      });
      if (!data) throw new Error("places failed");
      return data;
    },
  });
  const isAdmin = useSession().data?.user.is_admin === true;
  const role = useLibraries().data?.find((l) => l.id === copy.library_id)?.role;
  const [editing, setEditing] = useState(false);
  const [editingCopy, setEditingCopy] = useState(false);
  const e = edition.data;
  if (!e) return <p aria-busy="true">{t("common.loading")}</p>;

  const place = places.data?.find((p) => p.id === copy.place_id)?.name;
  // One line per role, with the names in the order the book gives them.
  const byRole = new Map<string, string[]>();
  for (const c of e.contributors ?? []) {
    const role = c.role === "other" ? (c.label ?? "") : t(`contributors.roles.${c.role}`);
    byRole.set(role, [...(byRole.get(role) ?? []), c.name]);
  }
  const details = [
    ...[...byRole].map(([role, names]) => [role, names.join(", ")]),
    [t("book.publisher"), e.publisher],
    [
      t(e.published_month ? "book.released" : "book.year"),
      releaseDate(i18n.language, e.published_year, e.published_month, e.published_day),
    ],
    [t("book.pages"), e.pages],
    [t("book.listPrice"), e.list_price ? money(e.list_price, i18n.language) : ""],
    [t("book.language"), e.language],
    [t("book.isbn"), e.isbn13],
    [t("book.place"), place],
    [t("copy.got"), copy.acquired_on],
    [
      t("copy.condition"),
      conditions.some((c) => c === copy.condition)
        ? t(`copy.conditions.${copy.condition}`)
        : copy.condition,
    ],
    [t("copy.kind"), copy.kind === "ebook" ? t("copy.kinds.ebook") : ""],
    [t("copy.format"), copy.format ? t(`copy.formats.${copy.format}`) : ""],
    [t("copy.price"), copy.price ? money(copy.price, i18n.language) : ""],
    [t("book.notes"), copy.notes],
  ].filter(([, value]) => Boolean(value));

  return (
    <main className="flex flex-col gap-6">
      <Link to="/library" className="self-start underline">
        {t("book.back")}
      </Link>
      <header className="flex gap-4">
        <Cover
          book={{ id: e.id, title: e.title, src: e.cover_url }}
          className="h-44 w-30 shrink-0"
        />
        <div className="flex min-w-0 flex-col gap-1">
          <h1 className="text-3xl leading-tight">{e.title}</h1>
          {e.subtitle && <p className="font-display text-lg text-subtle">{e.subtitle}</p>}
          <p>
            {e.author_records?.length
              ? e.author_records.map((a, n) => (
                  <Fragment key={a.id}>
                    {n > 0 && ", "}
                    <Link
                      to="/library"
                      search={{ author: a.id, by: a.name }}
                      className="underline decoration-line underline-offset-4"
                    >
                      {a.name}
                    </Link>
                  </Fragment>
                ))
              : e.authors.join(", ")}
          </p>
          {e.series_name && (
            <p className={muted}>
              {e.series_name}
              {e.series_position ? ` #${e.series_position}` : ""}
            </p>
          )}
        </div>
      </header>

      {copy.to_check && <ToCheck copy={copy} canEdit={canRefresh(role)} />}

      <Reading workId={e.work_id} />

      <Section title={t("labels.heading")}>
        {[
          { kind: "works" as const, id: e.work_id, of: e.title, title: t("labels.thisBook") },
          ...(e.author_records ?? []).map((a) => ({
            kind: "authors" as const,
            id: a.id,
            of: a.name,
            title: t("labels.author", { name: a.name }),
          })),
          ...(e.series_id && e.series_name
            ? [
                {
                  kind: "series" as const,
                  id: e.series_id,
                  of: e.series_name,
                  title: t("labels.series", { name: e.series_name }),
                },
              ]
            : []),
        ].map((target) => (
          <div key={target.id} className="flex flex-col gap-1">
            <h3 className="text-sm text-subtle">{target.title}</h3>
            <LabelPicker
              kind={target.kind}
              targetId={target.id}
              libraryId={copy.library_id}
              name={target.of}
            />
          </div>
        ))}
      </Section>

      <dl className="grid grid-cols-[auto_1fr] gap-x-4 gap-y-1">
        {details.map(([label, value]) => (
          <div key={String(label)} className="contents">
            <dt className="text-subtle">{label}</dt>
            <dd className="break-words">{value}</dd>
          </div>
        ))}
      </dl>
      {canRefresh(role) && (
        <>
          <button
            type="button"
            className={`${secondary} self-start`}
            aria-expanded={editingCopy}
            onClick={() => setEditingCopy(!editingCopy)}
          >
            {t("copy.edit")}
          </button>
          {editingCopy && <CopyEditor copy={copy} onRemoved={onRemoved} />}
        </>
      )}
      <Attachments kind="copy" id={copy.id} canEdit={canRefresh(role)} />
      {e.description && <p className="max-w-prose whitespace-pre-line">{e.description}</p>}

      <Lend instanceId={copy.id} />

      {(isAdmin || canRefresh(role)) && (
        <section className="flex flex-col gap-3">
          <button
            type="button"
            className={`${secondary} self-start`}
            aria-expanded={editing}
            onClick={() => setEditing(!editing)}
          >
            {t("book.edit")}
          </button>
          {editing && <EditionEditor editionId={e.id} isAdmin={isAdmin} />}
        </section>
      )}
    </main>
  );
}

/** My reading status in one tap, then my grade and comment. */
function Reading({ workId }: { workId: string }) {
  const { t } = useTranslation();
  const state = useQuery({
    queryKey: ["work-state", workId],
    queryFn: async () => {
      const { data } = await api.GET("/v1/works/{id}/me", { params: { path: { id: workId } } });
      if (!data) throw new Error("state failed");
      return data;
    },
  });
  const params = { params: { path: { id: workId } } };
  const done = useReadingChanged(workId);
  const setStatus = useMutation({
    // Tapping the current status again removes it.
    mutationFn: async (status: Status | null) => {
      const { error } = status
        ? await api.PUT("/v1/works/{id}/reading", { ...params, body: { status } })
        : await api.DELETE("/v1/works/{id}/reading", params);
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: done,
  });
  const saveReview = useMutation({
    mutationFn: async (body: { grade?: number; comment: string }) => {
      const { error } = await api.PUT("/v1/works/{id}/grade", { ...params, body });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: done,
  });
  if (!state.data) return null;
  const current = state.data.reading?.status;
  const error = setStatus.error ?? saveReview.error;
  return (
    <section className="flex flex-col gap-3 rounded-xl border border-line bg-surface p-4">
      <h2 className="text-lg">{t("book.status")}</h2>
      <fieldset className="flex flex-wrap gap-2">
        <legend className="sr-only">{t("book.status")}</legend>
        {statuses.map((s) => (
          <button
            key={s}
            type="button"
            aria-pressed={current === s}
            className={current === s ? primary : secondary}
            onClick={() => setStatus.mutate(current === s ? null : s)}
          >
            {t(`book.statuses.${s}`)}
          </button>
        ))}
      </fieldset>
      <BookReadings workId={workId} />
      <ReviewForm
        grade={state.data.grade?.grade}
        comment={state.data.grade?.comment ?? ""}
        onSave={(review) => saveReview.mutate(review)}
      />
      {state.data.external_grades.length > 0 && (
        <ul className={`${muted} flex flex-wrap gap-x-4`}>
          {state.data.external_grades.map((g) => (
            <li key={g.source}>
              {g.source}: {g.grade}/{g.scale}
            </li>
          ))}
        </ul>
      )}
      {saveReview.isSuccess && <p role="status">{t("book.saved")}</p>}
      {error && <p role="alert">{error.message}</p>}
    </section>
  );
}

export function Lend({ instanceId }: { instanceId: string }) {
  const { t } = useTranslation();
  const qc = useQueryClient();
  const [who, setWho] = useState("");
  const [due, setDue] = useState("");
  const lend = useMutation({
    mutationFn: async () => {
      const { error } = await api.POST("/v1/instances/{id}/lend", {
        params: { path: { id: instanceId } },
        body: { counterparty: who, ...(due ? { due_on: due } : {}) },
      });
      if (error) throw new Error(problemMessage(error));
    },
    onSuccess: async () => {
      setWho("");
      setDue("");
      await qc.invalidateQueries({ queryKey: ["loans"] });
    },
  });
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e: FormEvent) => {
        e.preventDefault();
        lend.mutate();
      }}
    >
      <div className="flex gap-2">
        <input
          className={field}
          required
          value={who}
          onChange={(e) => setWho(e.target.value)}
          placeholder={t("book.lendTo")}
          aria-label={t("book.lendTo")}
        />
        <button type="submit" className={primary}>
          {t("book.lend")}
        </button>
      </div>
      <label className="flex items-center gap-2 text-sm">
        {t("loans.dueDate")}
        <input type="date" className={field} value={due} onChange={(e) => setDue(e.target.value)} />
      </label>
      {lend.isError && <p role="alert">{lend.error.message}</p>}
      {lend.isSuccess && <p role="status">{t("book.lent")}</p>}
    </form>
  );
}
