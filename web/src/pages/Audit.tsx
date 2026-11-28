import { useCallback, useEffect, useState } from "react";
import { api, ApiError, type AuditEntry, type System } from "../api";
import { ErrorNotice, Field, Loading, PageHead } from "../components";
import { actionLabel, describeValue, fieldLabel, formatDateTime } from "../format";

interface Page {
  entries: AuditEntry[];
  next_before: number | null;
}

interface Filters {
  system: string;
  actor: string;
  from: string;
  to: string;
}

const empty: Filters = { system: "", actor: "", from: "", to: "" };

function query(f: Filters, before?: number): string {
  const q = new URLSearchParams();
  if (f.system) q.set("system_id", f.system);
  if (f.actor.trim()) q.set("actor", f.actor.trim());
  if (f.from) q.set("from", f.from);
  if (f.to) q.set("to", f.to);
  if (before) q.set("before", String(before));
  return "/api/admin/audit?" + q.toString();
}

export function Audit() {
  const [systems, setSystems] = useState<System[]>([]);
  const [draft, setDraft] = useState<Filters>(empty);
  const [applied, setApplied] = useState<Filters>(empty);
  const [entries, setEntries] = useState<AuditEntry[] | null>(null);
  const [next, setNext] = useState<number | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [loadingMore, setLoadingMore] = useState(false);

  useEffect(() => {
    api<{ systems: System[] }>("/api/admin/systems")
      .then((r) => setSystems(r.systems))
      .catch(() => setSystems([]));
  }, []);

  const fetchPage = useCallback((f: Filters) => {
    setEntries(null);
    setError(null);
    api<Page>(query(f))
      .then((p) => {
        setEntries(p.entries);
        setNext(p.next_before);
      })
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar a auditoria."));
  }, []);

  useEffect(() => {
    fetchPage(applied);
  }, [applied, fetchPage]);

  const more = async () => {
    if (!next) return;
    setLoadingMore(true);
    try {
      const p = await api<Page>(query(applied, next));
      setEntries((list) => [...(list ?? []), ...p.entries]);
      setNext(p.next_before);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Não foi possível carregar mais registros.");
    } finally {
      setLoadingMore(false);
    }
  };

  const names = new Map(systems.map((s) => [s.id, s]));
  const filtered = applied.system || applied.actor || applied.from || applied.to;

  return (
    <>
      <PageHead title="Auditoria">Todas as mudanças administrativas, da mais recente para a mais antiga.</PageHead>
      <form
        className="filters"
        onSubmit={(e) => {
          e.preventDefault();
          setApplied({ ...draft });
        }}
      >
        <Field id="f-system" label="Sistema">
          <select id="f-system" value={draft.system} onChange={(e) => setDraft({ ...draft, system: e.target.value })}>
            <option value="">Todos</option>
            {systems.map((s) => (
              <option key={s.id} value={s.id}>
                {s.name} (/{s.route})
              </option>
            ))}
          </select>
        </Field>
        <Field id="f-actor" label="Autor">
          <input
            id="f-actor"
            type="search"
            placeholder="Nome da pessoa ou da chave"
            value={draft.actor}
            onChange={(e) => setDraft({ ...draft, actor: e.target.value })}
          />
        </Field>
        <Field id="f-from" label="De">
          <input id="f-from" type="date" value={draft.from} onChange={(e) => setDraft({ ...draft, from: e.target.value })} />
        </Field>
        <Field id="f-to" label="Até">
          <input id="f-to" type="date" value={draft.to} onChange={(e) => setDraft({ ...draft, to: e.target.value })} />
        </Field>
        <div className="form-actions">
          <button type="submit" className="btn">
            Filtrar
          </button>
          {filtered && (
            <button
              type="button"
              className="btn quiet"
              onClick={() => {
                setDraft(empty);
                setApplied(empty);
              }}
            >
              Limpar
            </button>
          )}
        </div>
      </form>

      <ErrorNotice error={error} />
      {!entries && !error && <Loading what="a auditoria" />}
      {entries && entries.length === 0 && (
        <div className="empty">
          <p>{filtered ? "Nenhuma mudança com esses filtros." : "Nenhuma mudança registrada ainda."}</p>
        </div>
      )}
      {entries && entries.length > 0 && (
        <>
          <table className="table">
            <thead>
              <tr>
                <th scope="col">Quando</th>
                <th scope="col">Autor</th>
                <th scope="col">Ação</th>
                <th scope="col">Item</th>
                <th scope="col">Mudanças</th>
              </tr>
            </thead>
            <tbody>
              {entries.map((e) => (
                <tr key={e.id}>
                  <td className="num" data-label="Quando">{formatDateTime(e.at)}</td>
                  <td data-label="Autor">
                    {e.actor_name}
                    {e.actor_kind !== "pessoa" && (
                      <>
                        <br />
                        <span className="actor-kind">{e.actor_kind === "chave" ? "chave de registro" : "operação"}</span>
                      </>
                    )}
                  </td>
                  <td data-label="Ação">{actionLabel[e.action] ?? e.action}</td>
                  <td data-label="Item">{target(e, names)}</td>
                  <td data-label="Mudanças">
                    <Changes entry={e} />
                  </td>
                </tr>
              ))}
            </tbody>
          </table>
          {next && (
            <div className="more">
              <button className="btn quiet" onClick={more} disabled={loadingMore}>
                {loadingMore ? "Carregando…" : "Carregar mais antigos"}
              </button>
            </div>
          )}
        </>
      )}
    </>
  );
}

function target(e: AuditEntry, names: Map<string, System>) {
  if (e.target_kind === "role") {
    const role = (e.after?.role ?? e.before?.role) as string | undefined;
    const s = e.system_id ? names.get(e.system_id) : undefined;
    return (
      <>
        Role {role}
        {s && (
          <>
            {" "}
            em {s.name}
          </>
        )}
      </>
    );
  }
  if (e.target_kind === "chave") {
    const name = (e.after?.name ?? e.before?.name) as string | undefined;
    return <>Chave {name}</>;
  }
  if (e.target_kind === "notificacao") {
    const title = (e.after?.title ?? e.before?.title) as string | undefined;
    return <>Notificação “{title}”</>;
  }
  if (e.target_kind === "credencial") {
    const name = (e.after?.name ?? e.before?.name) as string | undefined;
    const s = e.system_id ? names.get(e.system_id) : undefined;
    return (
      <>
        Credencial {name}
        {s && (
          <>
            {" "}
            de {s.name}
          </>
        )}
      </>
    );
  }
  const s = e.system_id ? names.get(e.system_id) : undefined;
  const name = (e.after?.name ?? e.before?.name ?? s?.name) as string | undefined;
  const route = (e.after?.route ?? e.before?.route ?? s?.route) as string | undefined;
  return (
    <>
      {name}
      {route && (
        <>
          {" "}
          <code>/{route}</code>
        </>
      )}
    </>
  );
}

const hidden = new Set(["id", "system_id"]);

function Changes({ entry }: { entry: AuditEntry }) {
  const { before, after } = entry;
  if (!before && after) {
    return <span className="muted">Criação</span>;
  }
  if (!before || !after) return null;
  const keys = Object.keys(after).filter((k) => !hidden.has(k) && JSON.stringify(before[k]) !== JSON.stringify(after[k]));
  if (after.image_replaced) keys.push("image_replaced");
  const unique = [...new Set(keys)].filter((k) => k !== "has_image" || !after.image_replaced);
  if (unique.length === 0) return <span className="muted">Sem diferença visível</span>;
  return (
    <ul className="changes">
      {unique.map((k) => (
        <li key={k}>
          <span className="field-name">{fieldLabel[k] ?? k}: </span>
          {k === "image_replaced" ? (
            <ins>nova imagem</ins>
          ) : (
            <>
              <del>{describeValue(before[k])}</del> → <ins>{describeValue(after[k])}</ins>
            </>
          )}
        </li>
      ))}
    </ul>
  );
}
