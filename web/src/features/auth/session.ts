import { type QueryClient, useMutation, useQuery, useQueryClient } from "@tanstack/react-query";
import { api, problemMessage, type Schemas, setCsrfToken } from "../../api/client";
import { dbForUser } from "../../offline/db";
import { forgetRemembered, recall, remember } from "../../offline/remember";
import { getPasskey } from "./passkeys";

/**
 * The signed-in user, null when there is none. With the server out of reach, the last one seen,
 * without a CSRF token: enough to open the app and scan, not to change anything.
 */
export async function fetchSession() {
  try {
    const { data, response } = await api.GET("/v1/auth/session");
    if (response.status === 401) {
      forgetRemembered();
      return null;
    }
    if (data) {
      setCsrfToken(data.csrf_token);
      remember("user", data.user);
      return data;
    }
    if (response.status < 500) return null;
  } catch {
    /* no network */
  }
  const user = recall<Schemas["UserBody"]>("user");
  return user ? { user, csrf_token: "", expires_at: "" } : null;
}

type Session = Awaited<ReturnType<typeof fetchSession>>;

export const sessionQuery = {
  queryKey: ["session"],
  queryFn: fetchSession,
  // A session recalled offline is asked again at once, and until the server answers.
  staleTime: (q: { state: { data?: Session | undefined } }) =>
    isOffline(q.state.data) ? 0 : 5 * 60 * 1000,
};

/** Whether this session was recalled because the server could not be reached. */
export function isOffline(session: Session | undefined): boolean {
  return session?.csrf_token === "";
}

export function useSession() {
  return useQuery({
    ...sessionQuery,
    refetchInterval: (q) => (isOffline(q.state.data) ? 15_000 : false),
  });
}

export function useAuthActions() {
  const qc = useQueryClient();
  const done = async () => {
    await qc.invalidateQueries({ queryKey: ["session"] });
    await qc.invalidateQueries({ queryKey: ["libraries"] });
  };
  const login = useMutation({
    mutationFn: async (v: { email: string; password: string }) => {
      const { data, error } = await api.POST("/v1/auth/login", { body: v });
      if (!data) throw new Error(problemMessage(error));
      if (data.mfa_required) return { mfaToken: data.mfa_token ?? "" };
      setCsrfToken(data.csrf_token ?? "");
      return { mfaToken: null };
    },
    onSuccess: (r) => (r.mfaToken === null ? done() : undefined),
  });
  const completeMfa = useMutation({
    mutationFn: async (v: { mfaToken: string; code: string }) => {
      const { data, error } = await api.POST("/v1/auth/mfa", {
        body: { mfa_token: v.mfaToken, code: v.code },
      });
      if (!data) throw new Error(problemMessage(error));
      setCsrfToken(data.csrf_token ?? "");
    },
    onSuccess: done,
  });
  const register = useMutation({
    mutationFn: async (v: { email: string; password: string; name: string }) => {
      const { data, error } = await api.POST("/v1/auth/register", { body: v });
      if (!data) throw new Error(problemMessage(error));
      setCsrfToken(data.csrf_token);
    },
    onSuccess: done,
  });
  const passkeyLogin = useMutation({
    mutationFn: async () => {
      const begin = await api.POST("/v1/auth/passkey/begin");
      if (!begin.data) throw new Error(problemMessage(begin.error));
      const credential = await getPasskey(begin.data.options);
      const { data, error } = await api.POST("/v1/auth/passkey/finish", {
        body: { session_id: begin.data.session_id, credential },
      });
      if (!data) throw new Error(problemMessage(error));
      setCsrfToken(data.csrf_token ?? "");
    },
    onSuccess: done,
  });
  const logout = useMutation({
    mutationFn: async () => {
      await api.POST("/v1/auth/logout");
      setCsrfToken("");
    },
    onSuccess: async () => {
      await clearLocalData(qc);
      // A full load: nothing else would leave the page, and nothing of this user stays in memory.
      window.location.assign("/login");
    },
  });
  return { login, register, logout, completeMfa, passkeyLogin };
}

/** Forgets everything stored for the signed-out user: query cache and the offline database (including the scan outbox). */
export async function clearLocalData(qc: QueryClient): Promise<void> {
  const session = qc.getQueryData<{ user: { id: string } } | null>(["session"]);
  qc.clear();
  qc.setQueryData(["session"], null);
  forgetRemembered();
  setCsrfToken("");
  try {
    if (session) await dbForUser(session.user.id).delete();
  } catch {
    // the offline database may be unavailable (private mode); nothing to clear then
  }
}
