import { useCallback, useEffect, useState } from "react";
import { api, ApiError, type RuntimeCredential } from "../api";
import { describedBy, ErrorNotice, Field, Loading, SecretReceipt } from "../components";
import { formatDateTime } from "../format";

type Issued = RuntimeCredential & { value: string };

// CredentialsPanel lists the system's runtime credentials, which its pods use
// to write relations through the Hub's authorization API.
export function CredentialsPanel({ systemId }: { systemId: string }) {
  const base = `/api/systems/${systemId}/credentials`;
  const [list, setList] = useState<RuntimeCredential[] | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);
  const [issued, setIssued] = useState<Issued | null>(null);
  const [confirmRevoke, setConfirmRevoke] = useState<string | null>(null);

  const load = useCallback(
    () =>
      api<{ credentials: RuntimeCredential[] }>(base)
        .then((r) => setList(r.credentials))
        .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar as credenciais.")),
    [base],
  );

  useEffect(() => {
    load();
  }, [load]);

  const revoke = async (c: RuntimeCredential) => {
    setError(null);
    try {
      await api(`${base}/${c.id}/revoke`, { method: "POST" });
      setConfirmRevoke(null);
      setMessage(`A credencial ${c.name} foi revogada. Gravações com ela passam a ser recusadas na hora.`);
      await load();
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Não foi possível revogar a credencial.");
    }
  };

  return (
    <section className="credentials" aria-labelledby="credentials-title">
      <h2 className="section-title" id="credentials-title">
        Credenciais de execução
      </h2>
      <p className="muted credentials-lead">
        O sistema usa uma credencial em tempo de execução para gravar relações das regras por registro, como o pet ligado à clínica. Ela não dá acesso a
        roles nem a outros sistemas. Entregue o valor ao pod como segredo, na variável <code>HUB_RUNTIME_CREDENTIAL</code>.
      </p>
      <ErrorNotice error={error} />
      {message && (
        <div className="notice ok" role="status">
          {message}
        </div>
      )}
      {issued ? (
        <SecretReceipt
          title={`Credencial ${issued.name}`}
          value={issued.value}
          valueLabel="Valor da credencial"
          advice="Copie o valor agora e guarde como segredo do sistema no cluster. Ele não volta a aparecer: o Hub guarda só uma impressão da credencial."
          doneLabel="Já guardei a credencial"
          onDone={() => setIssued(null)}
        />
      ) : (
        <IssueCredential
          base={base}
          onIssued={(c) => {
            setIssued(c);
            setMessage(null);
            load();
          }}
        />
      )}

      {!list && !error && <Loading what="as credenciais" />}
      {list && list.length === 0 && (
        <div className="empty">
          <p>Nenhuma credencial emitida. O sistema só precisa de uma se usar regras por registro.</p>
        </div>
      )}
      {list && list.length > 0 && (
        <table className="table">
          <thead>
            <tr>
              <th scope="col">Nome</th>
              <th scope="col">Emitida</th>
              <th scope="col">Último uso</th>
              <th scope="col" className="actions">
                Situação
              </th>
            </tr>
          </thead>
          <tbody>
            {list.map((c) => (
              <tr key={c.id}>
                <td className="sys">
                  <strong>{c.name}</strong>
                </td>
                <td data-label="Emitida">
                  <span className="num">{formatDateTime(c.created_at)}</span>
                  <br />
                  <small className="muted">por {c.created_by_name}</small>
                </td>
                <td className="num" data-label="Último uso">
                  {c.last_used_at ? formatDateTime(c.last_used_at) : "—"}
                </td>
                <td className="actions">
                  {c.revoked_at ? (
                    <span className="revoked">
                      <span className="stamp disabled">Revogada</span>
                      <small className="muted mono">
                        {formatDateTime(c.revoked_at)}
                        {c.revoked_by_name && <> por {c.revoked_by_name}</>}
                      </small>
                    </span>
                  ) : confirmRevoke === c.id ? (
                    <div className="row-actions">
                      <button className="btn quiet small" onClick={() => setConfirmRevoke(null)}>
                        Cancelar
                      </button>
                      <button className="btn danger small" onClick={() => revoke(c)} autoFocus>
                        Revogar agora
                      </button>
                    </div>
                  ) : (
                    <button className="btn quiet small" aria-label={`Revogar a credencial ${c.name}`} onClick={() => setConfirmRevoke(c.id)}>
                      Revogar
                    </button>
                  )}
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </section>
  );
}

function IssueCredential({ base, onIssued }: { base: string; onIssued: (c: Issued) => void }) {
  const [name, setName] = useState("");
  const [fieldError, setFieldError] = useState<string | undefined>();
  const [busy, setBusy] = useState(false);
  const hint = "Use o ambiente ou o deployment, por exemplo pod-producao.";

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    setBusy(true);
    setFieldError(undefined);
    try {
      onIssued(await api<Issued>(base, { method: "POST", body: { name } }));
      setName("");
    } catch (err) {
      setFieldError(err instanceof ApiError ? (err.fields.name ?? err.message) : "Não foi possível emitir a credencial.");
    } finally {
      setBusy(false);
    }
  };

  return (
    <form className="issue-form" onSubmit={submit}>
      <Field id="cred-name" label="Nova credencial" hint={hint} error={fieldError}>
        <input
          id="cred-name"
          type="text"
          required
          maxLength={100}
          autoComplete="off"
          value={name}
          onChange={(e) => setName(e.target.value)}
          aria-invalid={fieldError ? true : undefined}
          aria-describedby={describedBy("cred-name", hint, fieldError)}
        />
      </Field>
      <button type="submit" className="btn" disabled={busy}>
        {busy ? "Emitindo…" : "Emitir credencial"}
      </button>
    </form>
  );
}
