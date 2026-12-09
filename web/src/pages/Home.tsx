import { useEffect, useState } from "react";
import { Link } from "react-router";
import { api, ApiError, imageURL, type LauncherCard } from "../api";
import { ErrorNotice, Loading, PageHead, SystemImage } from "../components";
import { useMe } from "../me";

// hostOf shows a system's address the way people type it.
function hostOf(url: string): string {
  try {
    return new URL(url).host;
  } catch {
    return url;
  }
}

export function Home() {
  const me = useMe();
  const [cards, setCards] = useState<LauncherCard[] | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api<{ systems: LauncherCard[] }>("/api/launcher")
      .then((r) => setCards(r.systems))
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar os sistemas."));
  }, []);

  const firstName = me.name.split(" ")[0];
  return (
    <>
      <PageHead title={`Olá, ${firstName}`}>{cards && cards.length > 0 ? "Escolha um sistema para entrar." : undefined}</PageHead>
      <ErrorNotice error={error} />
      {!cards && !error && <Loading what="os sistemas" />}
      {cards && cards.length === 0 && (
        <div className="empty">
          <h2>Ainda não há sistemas disponíveis para você</h2>
          <p>
            Os sistemas aparecem aqui quando o seu acesso é liberado. Se você precisa de um sistema que não está na lista,
            fale com quem administra o Hub na sua área.
          </p>
        </div>
      )}
      {cards && cards.length > 0 && (
        <ul className="slips" aria-label="Sistemas disponíveis" role="list">
          {cards.map((c) => (
            <li className="slip" key={c.id}>
              <a className="slip-link" href={c.url}>
                <div className="slip-image">
                  <SystemImage name={c.name} src={c.has_image ? imageURL(c) : null} />
                </div>
                <div className="slip-body">
                  <span className="slip-name">{c.name}</span>
                  <span className="slip-desc">{c.description || "Sem descrição."}</span>
                  <span className="slip-route">{hostOf(c.url)}</span>
                </div>
              </a>
              {c.owned && (
                <div className="slip-foot">
                  <Link to={`/editar/${c.id}`} aria-label={`Editar apresentação de ${c.name}`}>
                    Editar apresentação
                  </Link>
                </div>
              )}
            </li>
          ))}
        </ul>
      )}
    </>
  );
}
