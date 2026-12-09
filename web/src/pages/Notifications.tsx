import { useEffect, useState } from "react";
import { api, ApiError, type HubNotification } from "../api";
import { ErrorNotice, Loading, PageHead } from "../components";
import { formatDateTime } from "../format";
import { unreadLabel, useNotifications } from "../notifications";

export function Notifications() {
  const { state, markRead, markAllRead } = useNotifications();
  const [list, setList] = useState<HubNotification[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  // The live state says when something changed; the page then reloads the
  // full list, which goes further back than the state does.
  useEffect(() => {
    api<{ notifications: HubNotification[] }>("/api/notifications")
      .then((r) => setList(r.notifications))
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar as notificações."));
  }, [state]);

  const act = (fn: () => Promise<void>) => () => {
    setError(null);
    fn().catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível marcar como lida."));
  };

  return (
    <>
      <PageHead
        title="Notificações"
        aside={
          state.unread > 0 && (
            <button type="button" className="btn quiet" onClick={act(markAllRead)}>
              Marcar todas como lidas
            </button>
          )
        }
      >
        Avisos dos admins do Hub e dos sistemas que você usa, dos últimos 90 dias.
        {state.unread > 0 && <> Você tem {unreadLabel(state.unread)}.</>}
      </PageHead>
      <ErrorNotice error={error} />
      {!list && !error && <Loading what="as notificações" />}
      {list && list.length === 0 && (
        <div className="empty">
          <h2>Nenhuma notificação</h2>
          <p>Quando um admin do Hub ou um sistema que você usa enviar um aviso, ele aparece aqui e no menu do Hub dentro dos sistemas.</p>
        </div>
      )}
      {list && list.length > 0 && (
        <ul className="notes">
          {list.map((n) => (
            <li key={n.id} className={n.read ? "note" : "note unread"}>
              <div className="note-main">
                <h2 className="note-title">{n.title}</h2>
                {n.body && <p className="note-body">{n.body}</p>}
                <p className="note-meta">
                  {n.urgent && <span className="note-urgent">Urgente · </span>}
                  {!n.read && <span className="note-new">Nova · </span>}
                  {n.sender_name} · <span className="mono">{formatDateTime(n.created_at)}</span>
                </p>
              </div>
              <div className="note-actions">
                {n.link && (
                  <a className="btn ghost small" href={n.url || n.link} onClick={() => !n.read && markRead(n.id).catch(() => {})}>
                    Abrir
                  </a>
                )}
                {!n.read && (
                  <button type="button" className="btn quiet small" onClick={act(() => markRead(n.id))}>
                    Marcar como lida
                  </button>
                )}
              </div>
            </li>
          ))}
        </ul>
      )}
    </>
  );
}

// UrgentBanner shows the oldest unconfirmed urgent notification on every Hub
// screen until the person confirms it.
export function UrgentBanner() {
  const { state, markRead } = useNotifications();
  const n = state.urgent[0];
  return (
    <div role="alert">
      {n && (
        <section className="urgent-banner" aria-labelledby={`urgente-${n.id}`}>
          <span className="stamp refused">Urgente</span>
          <div className="urgent-text">
            <h2 id={`urgente-${n.id}`}>{n.title}</h2>
            {n.body && <p>{n.body}</p>}
            <p className="note-meta">
              {n.sender_name} · <span className="mono">{formatDateTime(n.created_at)}</span>
            </p>
          </div>
          <div className="urgent-actions">
            <button type="button" className="btn small" onClick={() => markRead(n.id).catch(() => {})}>
              Entendi
            </button>
            {n.link && (
              <a className="btn ghost small" href={n.url || n.link} onClick={() => markRead(n.id).catch(() => {})}>
                Abrir
              </a>
            )}
          </div>
        </section>
      )}
    </div>
  );
}
