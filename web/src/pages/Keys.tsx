import { useEffect, useRef, useState } from "react";
import { api, ApiError, type RegistrationKey, type System } from "../api";
import { describedBy, ErrorNotice, Field, Loading, PageHead } from "../components";
import { formatDateTime } from "../format";

type Issued = RegistrationKey & { value: string };

export function Keys() {
  const [keys, setKeys] = useState<RegistrationKey[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [issued, setIssued] = useState<Issued | null>(null);
  const [confirmRevoke, setConfirmRevoke] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  const load = () =>
    api<{ keys: RegistrationKey[] }>("/api/admin/registration-keys")
      .then((r) => setKeys(r.keys))
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar as chaves."));

  useEffect(() => {
    load();
  }, []);

  const revoke = async (k: RegistrationKey) => {
    try {
      await api(`/api/admin/registration-keys/${k.id}/revoke`, { method: "POST" });
      setConfirmRevoke(null);
      setMessage(`A chave ${k.name} foi revogada e deixou de funcionar.`);
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Não foi possível revogar a chave.");
    }
  };

  return (
    <>
      <PageHead title="Chaves de registro">
        Cada pipeline registra e atualiza o próprio sistema com uma chave. A chave fica ligada ao sistema no primeiro registro.
      </PageHead>
      <ErrorNotice error={error} />
      {message && (
        <div className="notice ok" role="status">
          {message}
        </div>
      )}
      {issued ? (
        <Receipt issued={issued} onDone={() => setIssued(null)} />
      ) : (
        <IssueForm
          onIssued={(k) => {
            setIssued(k);
            setMessage(null);
            load();
          }}
        />
      )}

      <h2 className="section-title">Chaves emitidas</h2>
      {!keys && !error && <Loading what="as chaves" />}
      {keys && keys.length === 0 && (
        <div className="empty">
          <p>Nenhuma chave emitida ainda. Emita a primeira acima e entregue o valor ao time do sistema.</p>
        </div>
      )}
      {keys && keys.length > 0 && (
        <table className="table">
          <thead>
            <tr>
              <th scope="col">Nome</th>
              <th scope="col">Sistema</th>
              <th scope="col">Emitida</th>
              <th scope="col">Último uso</th>
              <th scope="col" className="actions">
                Situação
              </th>
            </tr>
          </thead>
          <tbody>
            {keys.map((k) => (
              <tr key={k.id}>
                <td className="sys">
                  <strong>{k.name}</strong>
                </td>
                <td data-label="Sistema">{k.system ? <>{k.system.name} <code>/{k.system.route}</code></> : <span className="muted">Ainda sem sistema</span>}</td>
                <td data-label="Emitida">
                  <span className="num">{formatDateTime(k.created_at)}</span>
                  <br />
                  <small className="muted">por {k.created_by_name}</small>
                </td>
                <td className="num" data-label="Último uso">{k.last_used_at ? formatDateTime(k.last_used_at) : "—"}</td>
                <td className="actions">
                  {k.revoked_at ? (
                    <span className="revoked">
                      <span className="stamp disabled">Revogada</span>
                      <small className="muted mono">{formatDateTime(k.revoked_at)}</small>
                    </span>
                  ) : confirmRevoke === k.id ? (
                    <div className="row-actions">
                      <button className="btn quiet small" onClick={() => setConfirmRevoke(null)}>
                        Cancelar
                      </button>
                      <button className="btn danger small" onClick={() => revoke(k)} autoFocus>
                        Revogar agora
                      </button>
                    </div>
                  ) : (
                    <button className="btn quiet small" aria-label={`Revogar a chave ${k.name}`} onClick={() => setConfirmRevoke(k.id)}>
                      Revogar
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}

function IssueForm({ onIssued }: { onIssued: (k: Issued) => void }) {
  const [name, setName] = useState("");
  const [systemId, setSystemId] = useState("");
  const [systems, setSystems] = useState<System[]>([]);
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [busy, setBusy] = useState(false);
  const hint = "Use o nome do time ou do pipeline, por exemplo pipeline-cadastro-pets.";
  const systemHint = "Só para substituir a chave de um sistema já registrado.";

  useEffect(() => {
    api<{ systems: System[] }>("/api/admin/systems")
      .then((r) => setSystems(r.systems.filter((s) => s.status !== "refused")))
      .catch(() => setSystems([]));
  }, []);

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setFieldError(undefined);
    try {
      onIssued(await api<Issued>("/api/admin/registration-keys", { method: "POST", body: systemId ? { name, system_id: systemId } : { name } }));
      setName("");
      setSystemId("");
    } catch (err) {
      setFieldError(err instanceof ApiError ? (err.fields.name ?? err.message) : "Não foi possível emitir a chave.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="issue-form" onSubmit={submit}>
      <Field id="key-name" label="Nova chave" hint={hint} error={fieldError}>
        <input
          id="key-name"
          type="text"
          required
          maxLength={100}
          autoComplete="off"
          value={name}
          onChange={(e) => setName(e.target.value)}
          aria-invalid={fieldError ? true : undefined}
          aria-describedby={describedBy("key-name", hint, fieldError)}
        />
      </Field>
      <Field id="key-system" label="Sistema (opcional)" hint={systemHint}>
        <select id="key-system" value={systemId} onChange={(e) => setSystemId(e.target.value)} aria-describedby="key-system-hint">
          <option value="">Novo sistema, ligado no primeiro registro</option>
          {systems.map((s) => (
            <option key={s.id} value={s.id}>
              {s.name} (/{s.route})
            </option>
          ))}
        </select>
      </Field>
      <button type="submit" className="btn" disabled={busy}>
        {busy ? "Emitindo…" : "Emitir chave"}
      </button>
    </form>
  );
}

function Receipt({ issued, onDone }: { issued: Issued; onDone: () => void }) {
  const [copied, setCopied] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(issued.value);
      setCopied(true);
    } catch {
      setCopied(false);
    }
  };

  return (
    <section className="receipt" aria-labelledby="receipt-title">
      <span className="stamp approved" aria-hidden="true">
        Emitida
      </span>
      <h2 id="receipt-title" tabIndex={-1} ref={heading}>
        Chave {issued.name}
      </h2>
      <p>Copie o valor agora e guarde como segredo do pipeline. Ele não volta a aparecer: o Hub guarda só uma impressão da chave.</p>
      <div className="key-value">
        <output aria-label="Valor da chave">{issued.value}</output>
        <button type="button" className="btn ghost" onClick={copy}>
          {copied ? "Copiada" : "Copiar"}
        </button>
      </div>
      <p className="muted" role="status">
        {copied ? "Valor copiado para a área de transferência." : " "}
      </p>
      <div className="form-actions">
        <button type="button" className="btn" onClick={onDone}>
          Já guardei a chave
        </button>
      </div>
    </section>
  );
}
