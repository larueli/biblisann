import { useQuery } from "@tanstack/react-query";
import { Link } from "@tanstack/react-router";
import { useTranslation } from "react-i18next";
import { api } from "../../api/client";
import { secondary } from "../../app/ui";

/** The way to the photo screen, only where the server reads photos. */
export function PhotoLink({ libraryId }: { libraryId: string }) {
  const { t } = useTranslation();
  const model = useQuery({
    queryKey: ["shelf-photo"],
    queryFn: async () => {
      const { data } = await api.GET("/v1/shelf-photo");
      if (!data) throw new Error("shelf photo failed");
      return data;
    },
  });
  if (!model.data?.model_host) return null;
  return (
    <Link to="/photo/$libraryId" params={{ libraryId }} className={`${secondary} self-start`}>
      {t("photo.link")}
    </Link>
  );
}
