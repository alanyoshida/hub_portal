import type { Status } from "./api";

export const statusLabel: Record<Status, string> = {
  pending: "Pendente",
  approved: "Aprovado",
  refused: "Recusado",
  disabled: "Desativado",
};

export const actionLabel: Record<string, string> = {
  registrar: "Registrou o sistema",
  atualizar_registro: "Atualizou o registro",
  aprovar: "Aprovou",
  recusar: "Recusou",
  desativar: "Desativou",
  reativar: "Reativou",
  trocar_dono: "Trocou o grupo dono",
  editar_apresentacao: "Editou a apresentação",
  emitir_chave: "Emitiu chave de registro",
  revogar_chave: "Revogou chave de registro",
  emitir_credencial: "Emitiu credencial de execução",
  revogar_credencial: "Revogou credencial de execução",
  publicar_modelo: "Publicou o modelo de permissões",
  criar_role: "Criou role",
  renomear_role: "Editou role",
  excluir_role: "Excluiu role",
  alterar_permissoes_role: "Mudou as permissões da role",
  conceder_role: "Concedeu role",
  retirar_role: "Retirou role",
  reconstruir_espelho: "Reconstruiu o espelho de autorização",
  enviar_notificacao: "Enviou notificação",
  entrar: "Entrou no sistema",
  acesso_recusado: "Teve o acesso recusado",
};

export const fieldLabel: Record<string, string> = {
  name: "nome",
  description: "descrição",
  route: "rota",
  internal_address: "endereço interno",
  status: "estado",
  owner_group: "grupo dono",
  refusal_reason: "motivo da recusa",
  has_image: "imagem",
  image_replaced: "imagem",
  revoked_at: "revogada em",
  system_id: "sistema",
  version: "versão do modelo",
  permissions: "permissões",
  affected_roles: "roles afetadas",
  role: "role",
  group: "grupo",
  groups: "grupos",
  added: "tuplas criadas",
  removed: "tuplas apagadas",
  title: "título",
  audience: "público",
  urgent: "urgente",
  link: "link",
};

const dateTime = new Intl.DateTimeFormat("pt-BR", { dateStyle: "short", timeStyle: "short" });
const dateOnly = new Intl.DateTimeFormat("pt-BR", { dateStyle: "short" });

export function formatDateTime(iso: string): string {
  return dateTime.format(new Date(iso));
}

export function formatDate(iso: string): string {
  return dateOnly.format(new Date(iso));
}

export function protocolNumber(n: number): string {
  return String(n).padStart(4, "0");
}

export function monogram(name: string): string {
  const words = name.trim().split(/\s+/).filter((w) => w.length > 2 || /^[A-ZÀ-Ý]/.test(w));
  const letters = (words.length ? words : [name]).slice(0, 2).map((w) => w[0]);
  return letters.join("").toUpperCase();
}

export function describeValue(v: unknown): string {
  if (v === null || v === undefined || v === "") return "vazio";
  if (Array.isArray(v)) return v.length ? v.join(", ") : "nenhuma";
  if (typeof v === "boolean") return v ? "sim" : "não";
  if (typeof v === "string" && v in statusLabel) return statusLabel[v as Status].toLowerCase();
  if (typeof v === "string" && /^\d{4}-\d{2}-\d{2}T/.test(v)) return formatDateTime(v);
  return String(v);
}
