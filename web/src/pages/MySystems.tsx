import { useEffect, useState } from "react";
import { Link } from "react-router";
import { api, ApiError, type System } from "../api";
import { ErrorNotice, Loading, PageHead, Stamp } from "../components";
import { protocolNumber } from "../format";

export function MySystems() {
  const [systems, setSystems] = useState<System[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api<{ systems: System[] }>("/api/my-systems")
      .then((r) => setSystems(r.systems))
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar seus sistemas."));
  }, []);

  return (
    <>
      <PageHead title="Meus sistemas">Os sistemas de que o seu grupo é dono. Aqui você cuida da apresentação e de quem tem acesso a cada um.</PageHead>
      <ErrorNotice error={error} />
      {!systems && !error && <Loading what="os seus sistemas" />}
      {systems && systems.length === 0 && (
        <div className="empty">
          <p>Seu grupo não é dono de nenhum sistema aprovado.</p>
        </div>
      )}
      {systems && systems.length > 0 && (
        <table className="table">
          <thead>
            <tr>
              <th scope="col">Nº</th>
              <th scope="col">Sistema</th>
              <th scope="col">Rota</th>
              <th scope="col">Estado</th>
              <th scope="col" className="actions">
                Ações
              </th>
            </tr>
          </thead>
          <tbody>
            {systems.map((s) => (
              <tr key={s.id}>
                <td className="num" data-label="Nº">
                  {protocolNumber(s.protocol)}
                </td>
                <td className="sys">
                  <strong>{s.name}</strong>
                  <small>Dono: {s.owner_group}</small>
                </td>
                <td data-label="Rota">
                  <code>/{s.route}</code>
                </td>
                <td data-label="Estado">
                  <Stamp status={s.status} />
                </td>
                <td className="actions">
                  <div className="row-actions">
                    <Link className="btn ghost small" to={`/sistemas/${s.id}/acesso`} aria-label={`Acesso de ${s.name}`}>
                      Acesso
                    </Link>
                    <Link className="btn quiet small" to={`/editar/${s.id}`} aria-label={`Editar apresentação de ${s.name}`}>
                      Apresentação
                    </Link>
                  </div>
                </td>
              </tr>
            ))}
          </tbody>
        </table>
      )}
    </>
  );
}
