import { useQuery } from "@tanstack/react-query";
import { dbForUser } from "./db";
import { flushOutbox, reconcileLibraries, syncIndex } from "./sync";

/**
 * Keeps the offline index of the current library up to date from any screen, and sends the scans
 * that waited for the network. Without it "do I own this?" would only work after a visit to Scan.
 */
export function useOfflineSync(userId: string | undefined, libraryId: string | null) {
  useQuery({
    queryKey: ["offline-sync", userId, libraryId],
    enabled: Boolean(userId && libraryId),
    staleTime: 60 * 1000,
    retry: false,
    queryFn: async () => {
      const db = dbForUser(userId as string);
      await reconcileLibraries(db);
      await flushOutbox(db);
      return syncIndex(libraryId as string, db);
    },
  });
}
