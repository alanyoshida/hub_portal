import { createContext, useCallback, useContext, useEffect, useState, type ReactNode } from "react";
import { api, type NotificationState } from "./api";

const empty: NotificationState = { unread: 0, recent: [], urgent: [] };

interface Notifications {
  state: NotificationState;
  markRead: (id: number) => Promise<void>;
  markAllRead: () => Promise<void>;
}

const NotificationsContext = createContext<Notifications>({ state: empty, markRead: async () => {}, markAllRead: async () => {} });

// NotificationsProvider keeps the person's notification state live with the
// Hub's stream; the browser reconnects it by itself.
export function NotificationsProvider({ children }: { children: ReactNode }) {
  const [state, setState] = useState<NotificationState>(empty);

  useEffect(() => {
    if (typeof EventSource !== "function") return;
    const stream = new EventSource("/api/notifications/stream");
    stream.addEventListener("state", (e) => {
      try {
        setState(JSON.parse((e as MessageEvent<string>).data) as NotificationState);
      } catch {
        // A malformed event is ignored; the next one carries the whole state.
      }
    });
    return () => stream.close();
  }, []);

  const markRead = useCallback(async (id: number) => {
    setState(await api<NotificationState>(`/api/notifications/${id}/read`, { method: "POST" }));
  }, []);
  const markAllRead = useCallback(async () => {
    setState(await api<NotificationState>("/api/notifications/read-all", { method: "POST" }));
  }, []);

  return <NotificationsContext.Provider value={{ state, markRead, markAllRead }}>{children}</NotificationsContext.Provider>;
}

export function useNotifications(): Notifications {
  return useContext(NotificationsContext);
}

export function unreadLabel(n: number): string {
  return n === 1 ? "1 não lida" : `${n} não lidas`;
}
