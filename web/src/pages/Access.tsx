import { useCallback, useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import { api, ApiError, type AccessView, type Role } from "../api";
import { describedBy, ErrorNotice, Field, Loading, PageHead, Stamp } from "../components";
import { formatDateTime } from "../format";
import { useMe } from "../me";
import { CredentialsPanel } from "./Credentials";

export function Access() {
  const { id } = useParams();
  const me = useMe();
  const [view, setView] = useState<AccessView | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const [message, setMessage] = useState<string | null>(null);

  useEffect(() => {
    api<AccessView>(`/api/systems/${id}/access`)
      .then(setView)
      .catch((e: unknown) =>
        setLoadError(
          e instanceof ApiError && e.status === 403
            ? "Você não pode gerenciar o acesso deste sistema. Só admins e o grupo dono fazem isso."
            : e instanceof ApiError && e.status === 404
              ? "Sistema não encontrado."
              : "Não foi possível carregar o acesso do sistema.",
        ),
      );
  }, [id]);

  // Every change answers with the whole access view, so the page always shows
  // what the Hub stored.
  const run = useCallback(
    async (path: string, method: string, body: unknown, done: string): Promise<boolean> => {
      setError(null);
      setMessage(null);
      try {
        setView(await api<AccessView>(path, { method, body }));
        setMessage(done);
        return true;
      } catch (e) {
        if (e instanceof ApiError && Object.keys(e.fields).length) {
          setError(Object.values(e.fields).join(" "));
        } else {
          setError(e instanceof ApiError ? e.message : "Não foi possível concluir.");
        }
        return false;
      }
    },
    [],
  );

  if (loadError) {
    return (
      <>
        <PageHead title="Acesso" />
        <ErrorNotice error={loadError} />
        <Link to="/">Voltar ao início</Link>
      </>
    );
  }
  if (!view) return <Loading what="o acesso" />;

  const { system: sys, permissions: model } = view;
  const base = `/api/systems/${sys.id}`;
  const back = me.is_admin ? "/admin/sistemas" : "/meus-sistemas";

  return (
    <>
      <PageHead title={`Acesso de ${sys.name}`}>
        Quem tem uma role aqui entra no sistema e recebe as permissões dela. As roles são concedidas a grupos do diretório.
      </PageHead>
      <dl className="facts">
        <dt>Estado</dt>
        <dd>
          <Stamp status={sys.status} />
        </dd>
        <dt>Rota</dt>
        <dd>
          <code>/{sys.route}</code>
        </dd>
        <dt>Modelo</dt>
        <dd>
          {model.published ? (
            <>
              Versão {model.version}, publicada em <span className="mono">{formatDateTime(model.published_at!)}</span> por{" "}
              {model.published_by}
            </>
          ) : (
            <span className="muted">Ainda não publicado pelo pipeline do sistema. As roles podem ser criadas, mas não há permissões para escolher.</span>
          )}
        </dd>
      </dl>

      <ErrorNotice error={error} />
      {message && (
        <div className="notice ok" role="status">
          {message}
        </div>
      )}

      <NewRole onCreate={(name, description) => run(`${base}/roles`, "POST", { name, description }, `Role ${name} criada.`)} />

      <h2 className="section-title">Roles</h2>
      {view.roles.length === 0 ? (
        <div className="empty">
          <p>Nenhuma role ainda. Crie uma acima, escolha as permissões e conceda a um grupo para que as pessoas entrem no sistema.</p>
        </div>
      ) : (
        <div className="roles">
          {view.roles.map((role) => (
            <RoleCard key={role.id} role={role} available={model.permissions} base={`${base}/roles/${role.id}`} run={run} />
          ))}
        </div>
      )}

      {sys.status !== "refused" && <CredentialsPanel systemId={sys.id} />}

      {view.can_sync && <SyncPanel systemId={sys.id} />}

      <p className="more">
        <Link to={back}>Voltar</Link>
      </p>
    </>
  );
}

type Run = (path: string, method: string, body: unknown, done: string) => Promise<boolean>;

function NewRole({ onCreate }: { onCreate: (name: string, description: string) => Promise<boolean> }) {
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [busy, setBusy] = useState(false);
  return (
    <form
      className="issue-form"
      onSubmit={async (e) => {
        e.preventDefault();
        setBusy(true);
        if (await onCreate(name.trim(), description.trim())) {
          setName("");
          setDescription("");
        }
        setBusy(false);
      }}
    >
      <Field id="role-name" label="Nova role">
        <input id="role-name" type="text" required maxLength={80} autoComplete="off" placeholder="Operador" value={name} onChange={(e) => setName(e.target.value)} />
      </Field>
      <Field id="role-desc" label="Descrição (opcional)">
        <input id="role-desc" type="text" maxLength={300} autoComplete="off" value={description} onChange={(e) => setDescription(e.target.value)} />
      </Field>
      <button type="submit" className="btn" disabled={busy || !name.trim()}>
        {busy ? "Criando…" : "Criar role"}
      </button>
    </form>
  );
}

function RoleCard({ role, available, base, run }: { role: Role; available: string[]; base: string; run: Run }) {
  const [selected, setSelected] = useState<string[]>(role.permissions);
  const [group, setGroup] = useState("");
  const [renaming, setRenaming] = useState(false);
  const [name, setName] = useState(role.name);
  const [description, setDescription] = useState(role.description);
  const [confirmDelete, setConfirmDelete] = useState(false);
  const [busy, setBusy] = useState(false);

  useEffect(() => {
    setSelected(role.permissions);
    setName(role.name);
    setDescription(role.description);
  }, [role]);

  const dirty = [...selected].sort().join() !== [...role.permissions].sort().join();
  const act = async (f: () => Promise<boolean>) => {
    setBusy(true);
    const ok = await f();
    setBusy(false);
    return ok;
  };
  const toggle = (p: string) => setSelected((s) => (s.includes(p) ? s.filter((x) => x !== p) : [...s, p]));
  const headingId = `role-${role.id}`;
  const groupId = `group-${role.id}`;
  const groupHint = "Nome do grupo no diretório, como veterinarios.";

  return (
    <section className="role-card" aria-labelledby={headingId}>
      <header className="role-head">
        {renaming ? (
          <form
            className="role-rename"
            onSubmit={async (e) => {
              e.preventDefault();
              if (await act(() => run(base, "PATCH", { name: name.trim(), description: description.trim() }, `Role ${name.trim()} atualizada.`))) {
                setRenaming(false);
              }
            }}
          >
            <Field id={`${headingId}-name`} label="Nome">
              <input id={`${headingId}-name`} type="text" required maxLength={80} value={name} onChange={(e) => setName(e.target.value)} autoFocus />
            </Field>
            <Field id={`${headingId}-desc`} label="Descrição">
              <input id={`${headingId}-desc`} type="text" maxLength={300} value={description} onChange={(e) => setDescription(e.target.value)} />
            </Field>
            <div className="form-actions">
              <button type="button" className="btn quiet small" onClick={() => setRenaming(false)}>
                Cancelar
              </button>
              <button type="submit" className="btn small" disabled={busy}>
                Salvar
              </button>
            </div>
          </form>
        ) : (
          <div>
            <h3 id={headingId}>{role.name}</h3>
            {role.description && <p className="muted">{role.description}</p>}
          </div>
        )}
        {!renaming && !confirmDelete && (
          <div className="row-actions">
            <button className="btn quiet small" onClick={() => setRenaming(true)} aria-label={`Editar role ${role.name}`}>
              Editar
            </button>
            <button className="btn quiet small" onClick={() => setConfirmDelete(true)} aria-label={`Excluir role ${role.name}`}>
              Excluir
            </button>
          </div>
        )}
      </header>

      {confirmDelete && (
        <div className="inline-panel">
          <p>
            Excluir {role.name}? {role.groups.length > 0 ? "Os grupos que a receberam perdem o acesso que vinha dela." : "Ela ainda não foi concedida a nenhum grupo."}
          </p>
          <div className="form-actions">
            <button className="btn quiet" onClick={() => setConfirmDelete(false)} disabled={busy}>
              Cancelar
            </button>
            <button className="btn danger" disabled={busy} autoFocus onClick={() => act(() => run(base, "DELETE", undefined, `Role ${role.name} excluída.`))}>
              Excluir role
            </button>
          </div>
        </div>
      )}

      <div className="role-body">
        <fieldset className="perm-set">
          <legend>Permissões</legend>
          {available.length === 0 ? (
            <p className="muted">O modelo do sistema não declara permissões.</p>
          ) : (
            <div className="perm-grid">
              {available.map((p) => (
                <label key={p} className="perm">
                  <input type="checkbox" checked={selected.includes(p)} onChange={() => toggle(p)} />
                  <code>{p}</code>
                </label>
              ))}
            </div>
          )}
          {dirty && (
            <div className="form-actions">
              <button className="btn quiet small" onClick={() => setSelected(role.permissions)} disabled={busy}>
                Desfazer
              </button>
              <button
                className="btn small"
                disabled={busy}
                onClick={() => act(() => run(`${base}/permissions`, "PUT", { permissions: selected }, `Permissões de ${role.name} salvas.`))}
              >
                Salvar permissões
              </button>
            </div>
          )}
        </fieldset>

        <div className="grants">
          <h4>Grupos com esta role</h4>
          {role.groups.length === 0 ? (
            <p className="muted">Nenhum grupo ainda: ninguém entra pelo acesso desta role.</p>
          ) : (
            <ul className="group-list">
              {role.groups.map((g) => (
                <li key={g}>
                  <code>{g}</code>
                  <button
                    className="btn quiet small"
                    disabled={busy}
                    aria-label={`Retirar ${role.name} do grupo ${g}`}
                    onClick={() => act(() => run(`${base}/grants?group=${encodeURIComponent(g)}`, "DELETE", undefined, `${role.name} retirada de ${g}.`))}
                  >
                    Retirar
                  </button>
                </li>
              ))}
            </ul>
          )}
          <form
            className="grant-form"
            onSubmit={async (e) => {
              e.preventDefault();
              const g = group.trim();
              if (await act(() => run(`${base}/grants`, "POST", { group: g }, `${role.name} concedida a ${g}.`))) setGroup("");
            }}
          >
            <Field id={groupId} label="Conceder a um grupo" hint={groupHint}>
              <input
                id={groupId}
                type="text"
                className="mono"
                required
                autoComplete="off"
                spellCheck={false}
                value={group}
                onChange={(e) => setGroup(e.target.value)}
                aria-describedby={describedBy(groupId, groupHint)}
              />
            </Field>
            <button type="submit" className="btn ghost" disabled={busy || !group.trim()}>
              Conceder
            </button>
          </form>
        </div>
      </div>
    </section>
  );
}

function SyncPanel({ systemId }: { systemId: string }) {
  const [confirm, setConfirm] = useState(false);
  const [busy, setBusy] = useState(false);
  const [result, setResult] = useState<string | null>(null);
  const [error, setError] = useState<string | null>(null);
  const sync = async () => {
    setBusy(true);
    setError(null);
    try {
      const r = await api<{ added: number; removed: number }>(`/api/admin/systems/${systemId}/authz-sync`, { method: "POST" });
      setResult(
        r.added + r.removed === 0
          ? "O espelho já estava igual ao Hub."
          : `Espelho reconstruído: ${r.added} relações recriadas e ${r.removed} apagadas.`,
      );
      setConfirm(false);
    } catch (e) {
      setError(e instanceof ApiError ? e.message : "Não foi possível reconstruir o espelho.");
    } finally {
      setBusy(false);
    }
  };
  return (
    <section className="sync" aria-labelledby="sync-title">
      <h2 className="section-title" id="sync-title">
        Espelho de autorização
      </h2>
      <p className="muted">
        As roles e concessões acima são a fonte da verdade. Se as decisões de acesso não baterem com elas, reconstrua o espelho usado pelo
        gateway.
      </p>
      <ErrorNotice error={error} />
      {result && (
        <div className="notice ok" role="status">
          {result}
        </div>
      )}
      {confirm ? (
        <div className="form-actions">
          <button className="btn quiet" onClick={() => setConfirm(false)} disabled={busy}>
            Cancelar
          </button>
          <button className="btn" onClick={sync} disabled={busy} autoFocus>
            {busy ? "Reconstruindo…" : "Reconstruir agora"}
          </button>
        </div>
      ) : (
        <button className="btn quiet" onClick={() => setConfirm(true)}>
          Reconstruir espelho
        </button>
      )}
    </section>
  );
}
