"use client";

import { useCallback, useEffect, useState } from "react";
import { Filter, RefreshCw, Search } from "lucide-react";
import { Notice, Spinner } from "@/components/ui";
import { api } from "@/lib/api";
import { Call, CallDetail, User } from "@/lib/types";
import { categoryLabels, dateTime, statusLabels } from "@/lib/format";
import { CallWorkspace } from "./call-workspace";

export function CallsView({ user }: { user: User }) {
  const [calls, setCalls] = useState<Call[]>([]);
  const [selected, setSelected] = useState<string>();
  const [detail, setDetail] = useState<CallDetail>();
  const [loading, setLoading] = useState(true);
  const [detailLoading, setDetailLoading] = useState(false);
  const [error, setError] = useState("");
  const [status, setStatus] = useState("");
  const [scope, setScope] = useState("all");
  const [query, setQuery] = useState("");

  const loadCalls = useCallback(async (silent = false) => {
    if (!silent) setLoading(true); setError("");
    const params = new URLSearchParams({ limit: "200", scope });
    if (status) params.set("status", status); if (query.trim()) params.set("q", query.trim());
    try { const result = await api<{ calls: Call[] }>(`/admin/calls?${params}`); setCalls(result.calls ?? []); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Não foi possível carregar a fila."); }
    finally { if (!silent) setLoading(false); }
  }, [query, scope, status]);

  const loadDetail = useCallback(async (id: string, silent = false) => {
    if (!silent) setDetailLoading(true); setError("");
    try { setDetail(await api<CallDetail>(`/admin/calls/${encodeURIComponent(id)}`)); }
    catch (cause) { setError(cause instanceof Error ? cause.message : "Não foi possível abrir o chamado."); }
    finally { if (!silent) setDetailLoading(false); }
  }, []);

  useEffect(() => { void loadCalls(); }, [loadCalls]);
  useEffect(() => { if (selected) void loadDetail(selected); else setDetail(undefined); }, [selected, loadDetail]);
  useEffect(() => { const timer = window.setInterval(() => { void loadCalls(true); if (selected) void loadDetail(selected, true); }, 20000); return () => window.clearInterval(timer); }, [loadCalls, loadDetail, selected]);

  async function refreshCurrent() { await Promise.all([loadCalls(true), selected ? loadDetail(selected, true) : Promise.resolve()]); }

  return <div className={`calls-layout ${selected ? "calls-layout--selected" : ""}`}>
    <section className="call-queue">
      <header className="section-header"><div><p>Atendimento</p><h1>Chamados</h1></div><button className="icon-button" onClick={() => void loadCalls()} title="Atualizar fila" aria-label="Atualizar fila"><RefreshCw /></button></header>
      <div className="queue-tools"><label className="search-field"><Search /><span className="sr-only">Buscar chamado</span><input value={query} onChange={(event) => setQuery(event.target.value)} onKeyDown={(event) => event.key === "Enter" && void loadCalls()} placeholder="Nome, contato ou número" /></label><div className="queue-filters"><Filter aria-hidden="true" /><select aria-label="Escopo" value={scope} onChange={(event) => setScope(event.target.value)}><option value="all">Todos</option><option value="available">Disponíveis</option><option value="mine">Meus chamados</option></select><select aria-label="Status" value={status} onChange={(event) => setStatus(event.target.value)}><option value="">Qualquer status</option><option value="aberto">Abertos</option><option value="em_tratamento">Em atendimento</option><option value="encerrado">Encerrados</option></select></div></div>
      {error && !selected && <Notice>{error}</Notice>}
      <div className="queue-list">{loading ? <Spinner label="Carregando chamados" /> : calls.length === 0 ? <div className="empty-state"><h2>Nenhum chamado aqui</h2><p>Altere os filtros ou aguarde uma nova solicitação.</p></div> : calls.map((call) => <button key={call.id} className={`queue-item ${selected === call.id ? "queue-item--active" : ""}`} onClick={() => setSelected(call.id)}><div><strong>{call.name}</strong><span className={`status status--${call.status}`}>{statusLabels[call.status]}</span></div><p>{call.description}</p><footer><span>{categoryLabels[call.category] ?? call.category}</span><time>{dateTime(call.updated_at ?? call.created_at)}</time></footer></button>)}</div>
    </section>
    <section className="workspace-slot">{selected ? detailLoading && !detail ? <Spinner label="Abrindo chamado" /> : detail ? <CallWorkspace detail={detail} user={user} onBack={() => setSelected(undefined)} onRefresh={refreshCurrent} /> : <Notice>{error}</Notice> : <div className="workspace-empty"><span><HeadsetIcon /></span><h2>Escolha um chamado</h2><p>A conversa e as informações aparecerão aqui.</p></div>}</section>
  </div>;
}

function HeadsetIcon() { return <svg aria-hidden="true" viewBox="0 0 24 24" fill="none" stroke="currentColor" strokeWidth="1.8"><path d="M4 14v-2a8 8 0 0 1 16 0v2"/><path d="M18 19c0 1.1-.9 2-2 2h-3"/><rect x="3" y="13" width="4" height="6" rx="2"/><rect x="17" y="13" width="4" height="6" rx="2"/></svg>; }
