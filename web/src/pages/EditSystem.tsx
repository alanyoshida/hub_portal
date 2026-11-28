import { useEffect, useState } from "react";
import { Link, useParams } from "react-router";
import { api, ApiError, imageURL, readFileAsBase64, type System } from "../api";
import { describedBy, ErrorNotice, Field, Loading, PageHead, Stamp, SystemImage } from "../components";
import { protocolNumber } from "../format";
import { useMe } from "../me";

const maxImageBytes = 512 * 1024;

export function EditSystem() {
  const { id } = useParams();
  const me = useMe();
  const [system, setSystem] = useState<System | null>(null);
  const [loadError, setLoadError] = useState<string | null>(null);
  const [name, setName] = useState("");
  const [description, setDescription] = useState("");
  const [image, setImage] = useState<{ base64: string; preview: string } | null>(null);
  const [fields, setFields] = useState<Record<string, string>>({});
  const [error, setError] = useState<string | null>(null);
  const [saved, setSaved] = useState(false);
  const [busy, setBusy] = useState(false);
  const [fileKey, setFileKey] = useState(0);

  useEffect(() => {
    api<System>(`/api/systems/${id}`)
      .then((s) => {
        setSystem(s);
        setName(s.name);
        setDescription(s.description);
      })
      .catch((e: unknown) =>
        setLoadError(
          e instanceof ApiError && e.status === 403
            ? "Você não pode editar este sistema. Só admins e o grupo dono editam a apresentação."
            : e instanceof ApiError && e.status === 404
              ? "Sistema não encontrado."
              : "Não foi possível carregar o sistema.",
        ),
      );
  }, [id]);

  useEffect(() => () => {
    if (image) URL.revokeObjectURL(image.preview);
  }, [image]);

  const pickImage = async (file: File | undefined) => {
    setFields((f) => ({ ...f, image: "" }));
    if (!file) {
      setImage(null);
      return;
    }
    if (file.size > maxImageBytes) {
      setFields((f) => ({ ...f, image: "A imagem deve ter até 512 KB." }));
      return;
    }
    setImage({ base64: await readFileAsBase64(file), preview: URL.createObjectURL(file) });
  };

  const submit = async (e: React.FormEvent) => {
    e.preventDefault();
    if (!system) return;
    setBusy(true);
    setError(null);
    setSaved(false);
    setFields({});
    try {
      const body: Record<string, string> = { name, description };
      if (image) body.image = image.base64;
      const updated = await api<System>(`/api/systems/${system.id}`, { method: "PATCH", body });
      setSystem(updated);
      setImage(null);
      setFileKey((k) => k + 1);
      setSaved(true);
    } catch (err) {
      if (err instanceof ApiError && Object.keys(err.fields).length) {
        setFields(err.fields);
      } else {
        setError(err instanceof ApiError ? err.message : "Não foi possível salvar.");
      }
    } finally {
      setBusy(false);
    }
  };

  if (loadError) {
    return (
      <>
        <PageHead title="Editar apresentação" />
        <ErrorNotice error={loadError} />
        <Link to="/">Voltar ao início</Link>
      </>
    );
  }
  if (!system) return <Loading what="o sistema" />;

  const back = me.is_admin ? "/admin/sistemas" : "/meus-sistemas";
  const preview = image?.preview ?? (system.has_image ? imageURL(system) : null);
  const imageHint = "PNG, JPEG, GIF ou WebP, com até 512 KB. Proporção 16:10 fica melhor no card.";

  return (
    <>
      <PageHead title={`Editar ${system.name}`}>Nome, descrição e imagem são o que as pessoas veem no card da tela inicial.</PageHead>
      <dl className="facts">
        <dt>Nº</dt>
        <dd className="mono">{protocolNumber(system.protocol)}</dd>
        <dt>Estado</dt>
        <dd>
          <Stamp status={system.status} />
        </dd>
        <dt>Rota</dt>
        <dd>
          <code>/{system.route}</code>
        </dd>
        <dt>Endereço interno</dt>
        <dd>
          <code>{system.internal_address}</code>
        </dd>
        <dt>Grupo dono</dt>
        <dd className="mono">{system.owner_group ?? "—"}</dd>
      </dl>
      <ErrorNotice error={error} />
      {saved && (
        <div className="notice ok" role="status">
          Apresentação salva.
        </div>
      )}
      <form className="form" onSubmit={submit} noValidate>
        <Field id="name" label="Nome" error={fields.name}>
          <input
            id="name"
            type="text"
            required
            maxLength={100}
            value={name}
            onChange={(e) => setName(e.target.value)}
            aria-invalid={fields.name ? true : undefined}
            aria-describedby={describedBy("name", undefined, fields.name)}
          />
        </Field>
        <Field id="description" label="Descrição" hint="Até 500 caracteres." error={fields.description}>
          <textarea
            id="description"
            maxLength={500}
            value={description}
            onChange={(e) => setDescription(e.target.value)}
            aria-invalid={fields.description ? true : undefined}
            aria-describedby={describedBy("description", "Até 500 caracteres.", fields.description)}
          />
        </Field>
        <div className="field">
          <span className="label">Imagem do card</span>
          <div className="image-edit">
            <div className="slip-image">
              <SystemImage key={preview ?? "sem"} name={name || system.name} src={preview} />
            </div>
            <div className="field">
              <label htmlFor="image" className="visually-hidden">
                Escolher imagem
              </label>
              <input
                key={fileKey}
                id="image"
                type="file"
                accept="image/png,image/jpeg,image/gif,image/webp"
                onChange={(e) => pickImage(e.target.files?.[0])}
                aria-invalid={fields.image ? true : undefined}
                aria-describedby={describedBy("image", imageHint, fields.image)}
              />
              {fields.image ? (
                <span className="error" id="image-error">
                  {fields.image}
                </span>
              ) : (
                <span className="hint" id="image-hint">
                  {imageHint}
                </span>
              )}
            </div>
          </div>
        </div>
        <div className="form-actions">
          <button type="submit" className="btn" disabled={busy}>
            {busy ? "Salvando…" : "Salvar"}
          </button>
          <Link to={back} className="btn quiet">
            Voltar
          </Link>
        </div>
      </form>
    </>
  );
}
