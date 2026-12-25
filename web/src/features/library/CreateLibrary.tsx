import { useState } from "react";
import { useTranslation } from "react-i18next";
import { field, primary } from "../../app/ui";
import { useCreateLibrary } from "./useLibraries";

/** The first step for a new account: nothing else works without a library. */
export function CreateLibrary() {
  const { t } = useTranslation();
  const create = useCreateLibrary();
  const [name, setName] = useState("");
  return (
    <form
      className="flex flex-col gap-2"
      onSubmit={(e) => {
        e.preventDefault();
        create.mutate(name);
      }}
    >
      <p>{t("library.firstRun")}</p>
      <input
        className={field}
        required
        placeholder={t("library.namePlaceholder")}
        aria-label={t("library.name")}
        value={name}
        onChange={(e) => setName(e.target.value)}
      />
      <button type="submit" className={primary}>
        {t("library.create")}
      </button>
      {create.isError && <p role="alert">{create.error.message}</p>}
    </form>
  );
}
