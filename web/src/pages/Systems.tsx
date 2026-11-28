import { Fragment, useCallback, useEffect, useRef, useState } from "react";
import { Link } from "react-router";
import { api, ApiError, type Status, type System } from "../api";
import { describedBy, ErrorNotice, Field, Loading, PageHead, Stamp } from "../components";
import { formatDateTime, protocolNumber } from "../format";

type Filter = "all" | Status;
const filters: Filter[] = ["all", "pending", "approved", "refused", "disabled"];
const filterLabel: Record<Filter, string> = {
  all: "Todos",
  pending: "Pendentes",
  approved: "Aprovados",
  refused: "Recusados",
  disabled: "Desativados",
};

type Panel = { id: string; kind: "approve" | "refuse" | "disable" | "owner" } | null;

export function Systems() {
  const [systems, setSystems] = useState<System[] | null>(null);
  const [filter, setFilter] = useState<Filter>("pending");
  const [panel, setPanel] = useState<Panel>(null);
  const [pressed, setPressed] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  const load = useCallback(() => {
    return api<{ systems: System[] }>("/api/admin/systems")
      .then((r) => {
        setSystems(r.systems);
        setFilter((f) => (f === "pending" && !r.systems.some((s) => s.status === "pending") ? "all" : f));
      })
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar os sistemas."));
  }, []);

  useEffect(() => {
    load();
  }, [load]);

  const decided = (updated: System, msg: string) => {
    const previous = systems?.find((s) => s.id === updated.id);
    setSystems((list) => list?.map((s) => (s.id === updated.id ? updated : s)) ?? null);
    setPanel(null);
    if (previous && previous.status !== updated.status) setPressed(updated.id);
    setMessage(msg);
    setError(null);
  };

  const counts = Object.fromEntries(
    filters.map((f) => [f, systems ? systems.filter((s) => f === "all" || s.status === f).length : 0]),
  ) as Record<Filter, number>;
  // The row just decided stays in view under its old filter, so the person sees
  // its new stamp land instead of the row vanishing.
  const shown = systems?.filter((s) => filter === "all" || s.status === filter || s.id === pressed) ?? [];

  return (
    <>
      <PageHead title="Sistemas">
        Livro de protocolo dos sistemas registrados pelos pipelines. Aprove para colocar o sistema no ar e indicar o grupo
        dono.
      </PageHead>
      <ErrorNotice error={error} />
      {message && (
        <div className="notice ok" role="status">
          {message}
        </div>
      )}
      {!systems && !error && <Loading what="os sistemas" />}
      {systems && (
        <>
          <div className="tabs" role="tablist" aria-label="Filtrar por estado">
            {filters.map((f) => (
              <button
                key={f}
                role="tab"
                aria-selected={filter === f}
                onClick={() => {
                  setFilter(f);
                  setPanel(null);
                  setPressed(null);
                }}
              >
                {filterLabel[f]}
                <span className="count">{counts[f]}</span>
              </button>
            ))}
          </div>
          {shown.length === 0 ? (
            <div className="empty">
              <h2>{filter === "pending" ? "Nenhum sistema aguardando aprovação" : `Nenhum sistema ${filterLabel[filter].toLowerCase().replace(/s$/, "")}`}</h2>
              <p>
                {systems.length === 0
                  ? "Os sistemas aparecem aqui quando um pipeline os registra com uma chave de registro."
                  : "Escolha outro estado acima para ver os demais sistemas."}
              </p>
            </div>
          ) : (
            <table className="table">
              <thead>
                <tr>
                  <th scope="col">Nº</th>
                  <th scope="col">Sistema</th>
                  <th scope="col">Rota</th>
                  <th scope="col">Endereço interno</th>
                  <th scope="col">Estado</th>
                  <th scope="col" className="actions">
                    Ações
                  </th>
                </tr>
              </thead>
              <tbody>
                {shown.map((s) => {
                  const open = panel?.id === s.id ? panel : null;
                  return (
                    <Fragment key={s.id}>
                      <tr className={open ? "open" : undefined}>
                        <td className="num" data-label="Nº">{protocolNumber(s.protocol)}</td>
                        <td className="sys">
                          <strong>{s.name}</strong>
                          <small>{detail(s)}</small>
                        </td>
                        <td data-label="Rota">
                          <code>/{s.route}</code>
                        </td>
                        <td data-label="Endereço interno">
                          <code>{s.internal_address}</code>
                        </td>
                        <td data-label="Estado">
                          <Stamp key={`${s.id}-${s.status}`} status={s.status} pressed={pressed === s.id} />
                        </td>
                        <td className="actions">
                          <RowActions system={s} open={open} onOpen={(kind) => setPanel({ id: s.id, kind })} decided={decided} setError={setError} />
                        </td>
                      </tr>
                      {open && (
                        <tr className="panel-row">
                          <td colSpan={6}>
                            <DecisionPanel
                              system={s}
                              kind={open.kind}
                              onCancel={() => setPanel(null)}
                              decided={decided}
                            />
                          </td>
                        </tr>
                      )}
                    </Fragment>
                  );
                })}
              </tbody>
            </table>
          )}
        </>
      )}
    </>
  );
}

function detail(s: System): string {
  switch (s.status) {
    case "pending":
      return `Registrado em ${formatDateTime(s.registered_at)}`;
    case "refused":
      return `Motivo: ${s.refusal_reason}`;
    default:
      return `Dono: ${s.owner_group}`;
  }
}

function RowActions({
  system: s,
  open,
  onOpen,
  decided,
  setError,
}: {
  system: System;
  open: Panel;
  onOpen: (kind: NonNullable<Panel>["kind"]) => void;
  decided: (s: System, msg: string) => void;
  setError: (e: string | null) => void;
}) {
  const [busy, setBusy] = useState(false);
  const enable = async () => {
    setBusy(true);
    try {
      decided(await api<System>(`/api/admin/systems/${s.id}/enable`, { method: "POST" }), `${s.name} foi reativado.`);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Não foi possível reativar.");
    } finally {
      setBusy(false);
    }
  };
  const label = (verb: string) => `${verb} ${s.name}`;
  return (
    <div className="row-actions">
      {s.status === "pending" && (
        <>
          <button className="btn quiet small" aria-label={label("Recusar")} aria-expanded={open?.kind === "refuse"} onClick={() => onOpen("refuse")}>
            Recusar
          </button>
          <button className="btn small" aria-label={label("Aprovar")} aria-expanded={open?.kind === "approve"} onClick={() => onOpen("approve")}>
            Aprovar
          </button>
        </>
      )}
      {(s.status === "approved" || s.status === "disabled") && (
        <>
          <Link className="btn ghost small" to={`/sistemas/${s.id}/acesso`} aria-label={label("Acesso de")}>
            Acesso
          </Link>
          <Link className="btn quiet small" to={`/editar/${s.id}`} aria-label={label("Editar")}>
            Editar
          </Link>
          <button className="btn quiet small" aria-label={label("Trocar dono de")} aria-expanded={open?.kind === "owner"} onClick={() => onOpen("owner")}>
            Trocar dono
          </button>
        </>
      )}
      {s.status === "approved" && (
        <button className="btn quiet small" aria-label={label("Desativar")} aria-expanded={open?.kind === "disable"} onClick={() => onOpen("disable")}>
          Desativar
        </button>
      )}
      {s.status === "disabled" && (
        <button className="btn ghost small" aria-label={label("Reativar")} disabled={busy} onClick={enable}>
          Reativar
        </button>
      )}
    </div>
  );
}

function DecisionPanel({
  system: s,
  kind,
  onCancel,
  decided,
}: {
  system: System;
  kind: NonNullable<Panel>["kind"];
  onCancel: () => void;
  decided: (s: System, msg: string) => void;
}) {
  const [value, setValue] = useState(kind === "owner" ? (s.owner_group ?? "") : "");
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [error, setError] = useState<string | null>(null);
  const [busy, setBusy] = useState(false);
  const first = useRef<HTMLInputElement & HTMLTextAreaElement & HTMLButtonElement>(null);

  useEffect(() => {
    first.current?.focus();
  }, []);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setError(null);
    setFieldError(undefined);
    try {
      let updated: System;
      let msg: string;
      if (kind === "approve") {
        updated = await api<System>(`/api/admin/systems/${s.id}/approve`, { method: "POST", body: { owner_group: value } });
        msg = `${s.name} foi aprovado. Dono: ${updated.owner_group}.`;
      } else if (kind === "refuse") {
        updated = await api<System>(`/api/admin/systems/${s.id}/refuse`, { method: "POST", body: { reason: value } });
        msg = `${s.name} foi recusado. A rota /${s.route} está livre de novo.`;
      } else if (kind === "owner") {
        updated = await api<System>(`/api/admin/systems/${s.id}/owner`, { method: "PUT", body: { owner_group: value } });
        msg = `O grupo dono de ${s.name} agora é ${updated.owner_group}.`;
      } else {
        updated = await api<System>(`/api/admin/systems/${s.id}/disable`, { method: "POST" });
        msg = `${s.name} foi desativado e saiu da tela inicial de todos.`;
      }
      decided(updated, msg);
    } catch (err) {
      if (err instanceof ApiError && Object.keys(err.fields).length) {
        setFieldError(Object.values(err.fields)[0]);
      } else {
        setError(err instanceof ApiError ? err.message : "Não foi possível concluir.");
      }
      setBusy(false);
    }
  };

  const id = `panel-${s.id}`;
  return (
    <form className="inline-panel" onSubmit={submit} aria-label={panelTitle(kind, s)}>
      {kind === "approve" && (
        <>
          <p>Ao aprovar, {s.name} aparece na tela inicial dos integrantes do grupo dono, que passam a editar a apresentação dele.</p>
          <GroupField id={id} value={value} setValue={setValue} error={fieldError} inputRef={first} />
          <Actions busy={busy} onCancel={onCancel} confirm="Aprovar" />
        </>
      )}
      {kind === "owner" && (
        <>
          <GroupField id={id} value={value} setValue={setValue} error={fieldError} inputRef={first} />
          <Actions busy={busy} onCancel={onCancel} confirm="Trocar dono" />
        </>
      )}
      {kind === "refuse" && (
        <>
          <p>O time recebe o motivo e pode registrar de novo com a mesma chave, depois de corrigir.</p>
          <Field id={id} label="Motivo da recusa" error={fieldError}>
            <textarea
              id={id}
              ref={first}
              required
              maxLength={500}
              value={value}
              onChange={(e) => setValue(e.target.value)}
              aria-invalid={fieldError ? true : undefined}
              aria-describedby={describedBy(id, undefined, fieldError)}
            />
          </Field>
          <Actions busy={busy} onCancel={onCancel} confirm="Recusar" danger />
        </>
      )}
      {kind === "disable" && (
        <>
          <p>
            {s.name} sai da tela inicial de todos até ser reativado. A rota <code>/{s.route}</code> continua reservada e nada
            é apagado.
          </p>
          <div className="form-actions">
            <button type="button" className="btn quiet" onClick={onCancel} disabled={busy}>
              Cancelar
            </button>
            <button type="submit" className="btn danger" disabled={busy} ref={first}>
              Desativar
            </button>
          </div>
        </>
      )}
      {error && <p className="panel-error" role="alert">{error}</p>}
    </form>
  );
}

function panelTitle(kind: NonNullable<Panel>["kind"], s: System): string {
  return { approve: `Aprovar ${s.name}`, refuse: `Recusar ${s.name}`, owner: `Trocar dono de ${s.name}`, disable: `Desativar ${s.name}` }[kind];
}

function GroupField({
  id,
  value,
  setValue,
  error,
  inputRef,
}: {
  id: string;
  value: string;
  setValue: (v: string) => void;
  error?: string;
  inputRef: React.Ref<HTMLInputElement & HTMLTextAreaElement & HTMLButtonElement>;
}) {
  const hint = "Nome do grupo no diretório, como time-pets.";
  return (
    <Field id={id} label="Grupo dono" hint={hint} error={error}>
      <input
        id={id}
        ref={inputRef}
        type="text"
        required
        autoComplete="off"
        spellCheck={false}
        className="mono"
        value={value}
        onChange={(e) => setValue(e.target.value)}
        aria-invalid={error ? true : undefined}
        aria-describedby={describedBy(id, hint, error)}
      />
    </Field>
  );
}

function Actions({ busy, onCancel, confirm, danger }: { busy: boolean; onCancel: () => void; confirm: string; danger?: boolean }) {
  return (
    <div className="form-actions">
      <button type="button" className="btn quiet" onClick={onCancel} disabled={busy}>
        Cancelar
      </button>
      <button type="submit" className={`btn${danger ? " danger" : ""}`} disabled={busy}>
        {busy ? "Salvando…" : confirm}
      </button>
    </div>
  );
}

