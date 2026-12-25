import { type FormEvent, useState } from "react";
import { useTranslation } from "react-i18next";
import { field, secondary } from "../../app/ui";

export interface Review {
  grade?: number;
  comment: string;
}

/** The saved grade and comment are one record: the form starts from both, so neither gets lost. */
export function ReviewForm({
  grade,
  comment,
  onSave,
}: {
  grade?: number | undefined;
  comment: string;
  onSave: (review: Review) => void;
}) {
  const { t } = useTranslation();
  const [value, setValue] = useState(grade?.toString() ?? "");
  const [text, setText] = useState(comment);
  function submit(e: FormEvent) {
    e.preventDefault();
    onSave({ comment: text, ...(value ? { grade: Number(value) } : {}) });
  }
  return (
    <form className="flex flex-col gap-2" onSubmit={submit}>
      <label className="flex items-center gap-2">
        <span>{t("book.grade")}</span>
        <input
          type="number"
          min={1}
          max={10}
          className={`${field} w-24`}
          value={value}
          onChange={(e) => setValue(e.target.value)}
        />
      </label>
      <textarea
        className={field}
        rows={3}
        value={text}
        onChange={(e) => setText(e.target.value)}
        aria-label={t("book.comment")}
        placeholder={t("book.comment")}
      />
      <button type="submit" className={`${secondary} self-start`}>
        {t("book.save")}
      </button>
    </form>
  );
}
