export class ApiError extends Error {
  constructor(message: string, public status: number) {
    super(message);
  }
}

export async function api<T>(path: string, init: RequestInit = {}): Promise<T> {
  const headers = new Headers(init.headers);
  if (init.body && !headers.has("Content-Type")) headers.set("Content-Type", "application/json");
  const response = await fetch(`/api${path}`, {
    ...init,
    headers,
    credentials: "include",
    cache: "no-store",
  });
  if (!response.ok) {
    const payload = await response.json().catch(() => ({ error: "Não foi possível concluir a operação." }));
    throw new ApiError(translateError(payload.error), response.status);
  }
  if (response.status === 204) return undefined as T;
  return response.json() as Promise<T>;
}

function translateError(message?: string) {
  const errors: Record<string, string> = {
    "login required": "Sua sessão expirou. Entre novamente.",
    unauthorized: "E-mail, senha ou código inválido.",
    "mfa required": "Digite o código do aplicativo autenticador.",
    "security setup required": "Conclua a configuração de segurança.",
    "not found": "Chamado não encontrado. Confira o número informado.",
    "call is already assigned": "Este chamado já foi assumido.",
    "rate limit exceeded": "Muitas tentativas. Aguarde um pouco.",
    "account temporarily locked": "Conta temporariamente bloqueada. Tente novamente mais tarde.",
    "API temporarily unavailable": "Serviço temporariamente indisponível.",
  };
  return errors[message ?? ""] ?? message ?? "Não foi possível concluir a operação.";
}
