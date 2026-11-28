import { useEffect, useRef, useState, type ReactNode } from "react";
import type { Status } from "./api";
import { monogram, statusLabel } from "./format";

export function Stamp({ status, pressed = false }: { status: Status; pressed?: boolean }) {
  return <span className={`stamp ${status}${pressed ? " pressed" : ""}`}>{statusLabel[status]}</span>;
}

export function PageHead({ title, children, aside }: { title: string; children?: ReactNode; aside?: ReactNode }) {
  useEffect(() => {
    document.title = `${title} · Hub`;
  }, [title]);
  return (
    <div className="page-head">
      <div>
        <h1>{title}</h1>
        {children && <p>{children}</p>}
      </div>
      {aside}
    </div>
  );
}

export function SystemImage({ name, src }: { name: string; src: string | null }) {
  const [failed, setFailed] = useState(false);
  if (!src || failed) {
    return (
      <div className="slip-monogram" aria-hidden="true">
        {monogram(name)}
      </div>
    );
  }
  return <img src={src} alt="" loading="lazy" onError={() => setFailed(true)} />;
}

export function ErrorNotice({ error }: { error: string | null }) {
  const ref = useRef<HTMLDivElement>(null);
  useEffect(() => {
    if (error) ref.current?.focus();
  }, [error]);
  if (!error) return null;
  return (
    <div className="notice error" role="alert" tabIndex={-1} ref={ref}>
      {error}
    </div>
  );
}

export function Loading({ what }: { what: string }) {
  return (
    <p className="loading" role="status">
      Carregando {what}…
    </p>
  );
}

export function Field({
  id,
  label,
  hint,
  error,
  children,
}: {
  id: string;
  label: string;
  hint?: string;
  error?: string;
  children: ReactNode;
}) {
  return (
    <div className="field">
      <label htmlFor={id}>{label}</label>
      {children}
      {hint && !error && (
        <span className="hint" id={`${id}-hint`}>
          {hint}
        </span>
      )}
      {error && (
        <span className="error" id={`${id}-error`}>
          {error}
        </span>
      )}
    </div>
  );
}

export function describedBy(id: string, hint?: string, error?: string): string | undefined {
  if (error) return `${id}-error`;
  if (hint) return `${id}-hint`;
  return undefined;
}

// SecretReceipt shows a just-issued secret once, with a copy button, until the
// person says it is stored.
export function SecretReceipt({
  title,
  value,
  valueLabel,
  advice,
  doneLabel,
  onDone,
}: {
  title: string;
  value: string;
  valueLabel: string;
  advice: string;
  doneLabel: string;
  onDone: () => void;
}) {
  const [copied, setCopied] = useState(false);
  const heading = useRef<HTMLHeadingElement>(null);
  useEffect(() => {
    heading.current?.focus();
  }, []);

  const copy = async () => {
    try {
      await navigator.clipboard.writeText(value);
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
        {title}
      </h2>
      <p>{advice}</p>
      <div className="key-value">
        <output aria-label={valueLabel}>{value}</output>
        <button type="button" className="btn ghost" onClick={copy}>
          {copied ? "Copiada" : "Copiar"}
        </button>
      </div>
      <p className="muted" role="status">
        {copied ? "Valor copiado para a área de transferência." : " "}
      </p>
      <div className="form-actions">
        <button type="button" className="btn" onClick={onDone}>
          {doneLabel}
        </button>
      </div>
    </section>
  );
}
