export const categoryLabels: Record<string, string> = {
  acesso: "Acesso",
  financeiro: "Financeiro",
  tecnico: "Técnico",
  suporte_geral: "Suporte geral",
};

export const statusLabels: Record<string, string> = {
  aberto: "Aberto",
  em_tratamento: "Em atendimento",
  encerrado: "Encerrado",
};

export const roleLabels: Record<string, string> = {
  atendente: "Atendente",
  gerente: "Gerente",
  dev: "Desenvolvedor",
};

export function dateTime(value?: string) {
  if (!value) return "Não informado";
  const date = new Date(value);
  return Number.isNaN(date.getTime()) ? value : new Intl.DateTimeFormat("pt-BR", { dateStyle: "short", timeStyle: "short" }).format(date);
}

export function phone(value: string) {
  const digits = value.replace(/\D/g, "");
  return digits.length === 11 ? `(${digits.slice(0, 2)}) ${digits.slice(2, 7)}-${digits.slice(7)}` : value;
}

export function initials(name: string) {
  return name.trim().split(/\s+/).slice(0, 2).map((part) => part[0]?.toUpperCase()).join("") || "?";
}
