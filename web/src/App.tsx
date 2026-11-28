import { useEffect, useState } from "react";
import { BrowserRouter, Link, NavLink, Route, Routes } from "react-router";
import { api, ApiError, type Me } from "./api";
import { ErrorNotice, Loading, PageHead } from "./components";
import { MeContext, useMe } from "./me";
import { Home } from "./pages/Home";
import { Systems } from "./pages/Systems";
import { Keys } from "./pages/Keys";
import { Audit } from "./pages/Audit";
import { EditSystem } from "./pages/EditSystem";
import { Access } from "./pages/Access";
import { MySystems } from "./pages/MySystems";

export function App() {
  const [me, setMe] = useState<Me | null>(null);
  const [error, setError] = useState<string | null>(null);

  useEffect(() => {
    api<Me>("/api/me")
      .then(setMe)
      .catch((e: unknown) => setError(e instanceof ApiError ? e.message : "Não foi possível carregar o Hub."));
  }, []);

  if (error) {
    return (
      <main>
        <ErrorNotice error={error} />
      </main>
    );
  }
  if (!me) {
    return (
      <main>
        <Loading what="o Hub" />
      </main>
    );
  }
  return (
    <MeContext.Provider value={me}>
      <BrowserRouter>
        <Shell />
      </BrowserRouter>
    </MeContext.Provider>
  );
}

function Shell() {
  const me = useMe();
  return (
    <>
      <a className="skip-link" href="#conteudo">
        Ir para o conteúdo
      </a>
      <header className="topbar">
        <Link to="/" className="brand">
          Hub
        </Link>
        <nav aria-label="Principal">
          <ul className="nav">
            <li>
              <NavLink to="/" end>
                Início
              </NavLink>
            </li>
            {me.is_owner && (
              <li>
                <NavLink to="/meus-sistemas">Meus sistemas</NavLink>
              </li>
            )}
            {me.is_admin && (
              <>
                <li>
                  <NavLink to="/admin/sistemas">Sistemas</NavLink>
                </li>
                <li>
                  <NavLink to="/admin/chaves">Chaves de registro</NavLink>
                </li>
                <li>
                  <NavLink to="/admin/auditoria">Auditoria</NavLink>
                </li>
              </>
            )}
          </ul>
        </nav>
        <div className="who">
          <span>
            <strong>{me.name}</strong>
            {me.is_admin && <span> · admin</span>}
          </span>
          <form method="post" action="/_hub/auth/logout">
            <button type="submit" className="btn quiet small">
              Sair
            </button>
          </form>
        </div>
      </header>
      <main id="conteudo" tabIndex={-1}>
        <Routes>
          <Route path="/" element={<Home />} />
          <Route path="/admin/sistemas" element={<AdminOnly><Systems /></AdminOnly>} />
          <Route path="/admin/chaves" element={<AdminOnly><Keys /></AdminOnly>} />
          <Route path="/admin/auditoria" element={<AdminOnly><Audit /></AdminOnly>} />
          <Route path="/editar/:id" element={<EditSystem />} />
          <Route path="/sistemas/:id/acesso" element={<Access />} />
          <Route path="/meus-sistemas" element={<MySystems />} />
          <Route path="*" element={<NotFound />} />
        </Routes>
      </main>
    </>
  );
}

function AdminOnly({ children }: { children: React.ReactNode }) {
  const me = useMe();
  if (!me.is_admin) {
    return (
      <>
        <PageHead title="Sem permissão" />
        <div className="empty">
          <p>Esta área é só para admins do Hub. Quem é admin é definido pelos grupos do diretório da organização.</p>
          <p>
            <Link to="/">Voltar ao início</Link>
          </p>
        </div>
      </>
    );
  }
  return <>{children}</>;
}

function NotFound() {
  return (
    <>
      <PageHead title="Página não encontrada" />
      <div className="empty">
        <p>
          O endereço não existe no Hub. <Link to="/">Voltar ao início</Link>
        </p>
      </div>
    </>
  );
}
