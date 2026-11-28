import { useEffect, useState } from "react";
import { api, ApiError, type SentNotification } from "../api";
import { describedBy, ErrorNotice, Field, Loading, PageHead } from "../components";
import { formatDateTime } from "../format";

type Audience = "all" | "groups";

export function AdminNotifications() {
  const [sent, setSent] = useState<SentNotification[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  const load = () =>
    api<{ notifications: SentNotification[] }>("/api/admin/notifications")
      .then((r) => setSent(r.notifications))
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar as notificações enviadas."));

  useEffect(() => {
    load();
  }, []);

  return (
    <>
      <PageHead title="Enviar notificação">
        Avise todas as pessoas do Hub ou os grupos do diretório. A notificação aparece na tela do Hub e no menu do Hub dentro dos sistemas, na hora. O envio
        fica na auditoria.
      </PageHead>
      <ErrorNotice error={error} />
      {message && (
        <div className="notice ok" role="status">
          {message}
        </div>
      )}
      <SendForm
        onSent={(title) => {
          setMessage(`Notificação "${title}" enviada.`);
          load();
        }}
      />

      <h2 className="section-title">Enviadas por admins</h2>
      {!sent && !error && <Loading what="as notificações enviadas" />}
      {sent && sent.length === 0 && (
        <div className="empty">
          <p>Nenhuma notificação enviada ainda.</p>
        </div>
      )}
      {sent && sent.length > 0 && (
        <table className="table">
          <thead>
            <tr>
              <th scope="col">Notificação</th>
              <th scope="col">Público</th>
              <th scope="col">Enviada</th>
              <th scope="col" className="actions">
                Lida por
              </th>
            </tr>
          </thead>
          <tbody>
            {sent.map((n) => (
              <tr key={n.id}>
                <td className="sys">
                  <strong>{n.title}</strong>
                  {n.urgent && <small className="note-urgent">Urgente</small>}
                  {n.body && <small className="muted sent-body">{n.body}</small>}
                </td>
                <td data-label="Público">{n.audience === "all" ? "Todos" : <span className="mono">{(n.groups ?? []).join(", ")}</span>}</td>
                <td data-label="Enviada">
                  <span className="num">{formatDateTime(n.created_at)}</span>
                  <br />
                  <small className="muted">por {n.sender_name}</small>
                </td>
                <td className="actions num" data-label="Lida por">
                  {n.reads === 1 ? "1 pessoa" : `${n.reads} pessoas`}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}

function SendForm({ onSent }: { onSent: (title: string) => void }) {
  const [title, setTitle] = useState("");
  const [body, setBody] = useState("");
  const [link, setLink] = useState("");
  const [audience, setAudience] = useState<Audience>("all");
  const [groups, setGroups] = useState("");
  const [urgent, setUrgent] = useState(false);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [busy, setBusy] = useState(false);
  const hints = {
    title: "Até 120 caracteres. É o que aparece primeiro.",
    body: "Opcional, até 2000 caracteres.",
    link: "Opcional: um endereço do Hub, como /cadastro-pets/.",
    groups: "Nomes dos grupos do diretório, separados por vírgula.",
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setFields({});
    try {
      await api("/api/admin/notifications", {
        method: "POST",
        body: {
          title,
          body,
          link,
          urgent,
          audience,
          groups: audience === "groups" ? groups.split(",").map((g) => g.trim()).filter(Boolean) : [],
        },
      });
      onSent(title.trim());
      setTitle("");
      setBody("");
      setLink("");
      setGroups("");
      setUrgent(false);
    } catch (err) {
      setFields(err instanceof ApiError && Object.keys(err.fields).length ? err.fields : { title: err instanceof ApiError ? err.message : "Não foi possível enviar." });
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="send-form" onSubmit={submit}>
      <Field id="n-title" label="Título" hint={hints.title} error={fields.title}>
        <input
          id="n-title"
          type="text"
          required
          maxLength={120}
          value={title}
          onChange={(e) => setTitle(e.target.value)}
          aria-invalid={fields.title ? true : undefined}
          aria-describedby={describedBy("n-title", hints.title, fields.title)}
        />
      </Field>
      <Field id="n-body" label="Texto" hint={hints.body} error={fields.body}>
        <textarea
          id="n-body"
          maxLength={2000}
          value={body}
          onChange={(e) => setBody(e.target.value)}
          aria-invalid={fields.body ? true : undefined}
          aria-describedby={describedBy("n-body", hints.body, fields.body)}
        />
      </Field>
      <Field id="n-link" label="Link" hint={hints.link} error={fields.link}>
        <input
          id="n-link"
          type="text"
          value={link}
          onChange={(e) => setLink(e.target.value)}
          aria-invalid={fields.link ? true : undefined}
          aria-describedby={describedBy("n-link", hints.link, fields.link)}
        />
      </Field>
      <fieldset className="choice">
        <legend>Público</legend>
        <label>
          <input type="radio" name="audience" value="all" checked={audience === "all"} onChange={() => setAudience("all")} /> Todas as pessoas do Hub
        </label>
        <label>
          <input type="radio" name="audience" value="groups" checked={audience === "groups"} onChange={() => setAudience("groups")} /> Grupos do
          diretório
        </label>
      </fieldset>
      {audience === "groups" && (
        <Field id="n-groups" label="Grupos" hint={hints.groups} error={fields.groups}>
          <input
            id="n-groups"
            type="text"
            required
            value={groups}
            onChange={(e) => setGroups(e.target.value)}
            aria-invalid={fields.groups ? true : undefined}
            aria-describedby={describedBy("n-groups", hints.groups, fields.groups)}
          />
        </Field>
      )}
      <label className="check">
        <input type="checkbox" checked={urgent} onChange={(e) => setUrgent(e.target.checked)} /> Urgente: aparece sozinha na tela das pessoas até elas
        confirmarem
      </label>
      <div className="form-actions">
        <button type="submit" className="btn" disabled={busy}>
          {busy ? "Enviando…" : "Enviar notificação"}
        </button>
      </div>
    </form>
  );
}
